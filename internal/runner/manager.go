package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

var (
	// ErrInvalidDeployRequest indicates the trigger/mode combination or inputs are invalid.
	ErrInvalidDeployRequest = errors.New("invalid deployment request")
	// ErrNoTargetForBranch indicates that no target of the project follows the requested branch.
	ErrNoTargetForBranch = fmt.Errorf("%w: no target follows branch", ErrInvalidDeployRequest)
	// ErrNothingToRetry indicates a release without failed targets that can still be retried.
	ErrNothingToRetry = errors.New("no failed target can be retried; targets that already received a newer deployment are left alone")
	// ErrBusy indicates that deployments are running or waiting.
	ErrBusy = errors.New("deployments are running")
)

// DeployRequest specifies parameters to enqueue a deployment job.
type DeployRequest struct {
	ProjectID                  int64
	TriggerType                string // manual | webhook | upload | rollback
	ImageTag                   string
	CommitHash                 string
	CommitMessage              string
	TarPath                    string
	RollbackTargetDeploymentID int64
	// Branch selects every target that follows it. Empty means the primary target's branch.
	Branch string
	// TargetIDs selects specific targets instead.
	TargetIDs []int64
}

// job is the deployment of one release to one target.
type job struct {
	dep   *db.Deployment
	req   DeployRequest
	image string        // pinned release image, if one was built on the panel
	build *releaseBuild // build to wait for, which then provides image
}

// Manager coordinates per-target serialized deployment queues, concurrency limits, and recovery.
type Manager struct {
	db     *sql.DB
	cfg    *config.Config
	exec   executor.Executor
	logger *slog.Logger
	broker *LogBroker

	sem          chan struct{}
	verifyWindow time.Duration

	enqueueMu sync.Mutex // see startLocked
	queue     *turnQueue

	wg      sync.WaitGroup
	baseCtx context.Context
	cancel  context.CancelFunc
}

// NewManager constructs a deployment Manager with a default global concurrency limit of 4.
func NewManager(database *sql.DB, cfg *config.Config, exec executor.Executor, logger *slog.Logger) *Manager {
	baseCtx, cancel := context.WithCancel(context.Background())
	return &Manager{
		db:           database,
		cfg:          cfg,
		exec:         exec,
		logger:       logger,
		broker:       NewLogBroker(),
		sem:          make(chan struct{}, 4),
		verifyWindow: defaultVerifyWindow,
		queue:        newTurnQueue(),
		baseCtx:      baseCtx,
		cancel:       cancel,
	}
}

func (m *Manager) execForNode(nodeID int64) executor.Executor {
	return executor.ForNode(m.exec, nodeID)
}

// Broker returns the live deployment log pub/sub broker.
func (m *Manager) Broker() *LogBroker {
	return m.broker
}

// Recover marks any pending/running deployments interrupted by an earlier shutdown as failed.
func (m *Manager) Recover(ctx context.Context) error {
	interrupted, err := db.RecoverInterruptedDeployments(ctx, m.db)
	if err != nil {
		return err
	}
	for _, dep := range interrupted {
		if dep.LogFilePath == "" {
			continue
		}
		if _, statErr := os.Stat(dep.LogFilePath); statErr == nil {
			if f, openErr := os.OpenFile(dep.LogFilePath, os.O_APPEND|os.O_WRONLY, 0o640); openErr == nil {
				_, _ = fmt.Fprintf(f, "[%s] [recovery] deployment interrupted by server restart\n", time.Now().UTC().Format(time.RFC3339))
				_ = f.Close()
			}
		}
	}
	if len(interrupted) > 0 && m.logger != nil {
		m.logger.Warn("recovered interrupted deployments on startup", "count", len(interrupted))
	}
	return nil
}

// WhileIdle runs fn while no deployment can start, or returns ErrBusy if there are unfinished ones.
func (m *Manager) WhileIdle(fn func() error) error {
	m.enqueueMu.Lock()
	defer m.enqueueMu.Unlock()
	if !m.queue.empty() {
		return ErrBusy
	}
	return fn()
}

// Shutdown cancels in-flight jobs and waits for worker goroutines to exit until ctx expires.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.cancel()
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Enqueue starts a release like EnqueueRelease and returns its first deployment.
func (m *Manager) Enqueue(ctx context.Context, req DeployRequest) (*db.Deployment, error) {
	deployments, err := m.EnqueueRelease(ctx, req)
	if err != nil {
		return nil, err
	}
	return &deployments[0], nil
}

// prepareLogFile assigns the log file of a new deployment. Without one, the deployment fails when it starts.
func (m *Manager) prepareLogFile(dep *db.Deployment) {
	logPath := filepath.Join(m.cfg.DataDir, "logs", fmt.Sprintf("deployment-%d.log", dep.ID))
	err := os.MkdirAll(filepath.Dir(logPath), 0o750)
	if err == nil {
		err = db.SetDeploymentLogFilePath(context.Background(), m.db, dep.ID, logPath)
	}
	if err != nil {
		if m.logger != nil {
			m.logger.Error("prepare deployment log failed", "deployment_id", dep.ID, "error", err)
		}
		return
	}
	dep.LogFilePath = logPath
}

func validateDeployRequest(project *db.Project, req DeployRequest) error {
	if req.ImageTag != "" && project.DeployMode == "pull" && !db.ValidImageTag(req.ImageTag) {
		return fmt.Errorf("%w: image_tag must be a plain image tag, such as v1.2.0 or a commit hash", ErrInvalidDeployRequest)
	}
	switch req.TriggerType {
	case "manual", "webhook":
		if project.DeployMode != "build" && project.DeployMode != "pull" {
			return fmt.Errorf("%w: trigger %q requires build or pull deploy_mode", ErrInvalidDeployRequest, req.TriggerType)
		}
		if req.ImageTag != "" && project.DeployMode != "pull" {
			return fmt.Errorf("%w: image_tag requires deploy_mode=pull; this project builds its own image", ErrInvalidDeployRequest)
		}
	case "upload":
		if project.DeployMode != "upload" {
			return fmt.Errorf("%w: upload trigger requires project deploy_mode=upload", ErrInvalidDeployRequest)
		}
		if req.TarPath == "" {
			return fmt.Errorf("%w: tarball path is required for upload deployment", ErrInvalidDeployRequest)
		}
	case "rollback":
		if req.RollbackTargetDeploymentID <= 0 && req.ImageTag == "" {
			return fmt.Errorf("%w: deployment_id or image_tag is required for rollback", ErrInvalidDeployRequest)
		}
	default:
		return fmt.Errorf("%w: unsupported trigger_type %q", ErrInvalidDeployRequest, req.TriggerType)
	}
	return nil
}

func (m *Manager) acquireSlot() bool {
	select {
	case m.sem <- struct{}{}:
		return true
	case <-m.baseCtx.Done():
		return false
	}
}

func (m *Manager) releaseSlot() { <-m.sem }

func (m *Manager) runJob(j *job, t turn) {
	defer m.wg.Done()
	defer t.leave()

	// Ensure any uploaded tarball is always removed even if canceled before mode_upload runs.
	if j.req.TarPath != "" {
		defer func() { _ = os.Remove(j.req.TarPath) }()
	}

	if t.wait(m.baseCtx) != nil {
		m.abortTarget(j)
		return
	}
	if j.build != nil {
		select {
		case <-j.build.done:
			j.image = j.build.image
		case <-m.baseCtx.Done():
			m.abortTarget(j)
			return
		}
		if j.build.err != nil {
			err := m.track(j.dep, func(context.Context, *stepTracker, *DeploymentLogger) error {
				return fmt.Errorf("not started, because the build failed (deployment #%d)", j.build.dep.ID)
			})
			m.setProjectStatus(j, err)
			return
		}
	}

	project, target, err := m.loadStack(j)
	// Pulling or migrating on a worker costs the panel nothing, so those targets all update at once.
	pullsOnWorker := err == nil && target.NodeID > 1 && (j.image != "" || project.DeployMode == "pull" || j.dep.Kind == db.KindMigrate)
	if !pullsOnWorker {
		if !m.acquireSlot() {
			m.abortTarget(j)
			return
		}
		defer m.releaseSlot()
	}

	if err == nil && target.IsPrimary && j.dep.Kind == db.KindDeploy {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = db.UpdateProjectStatus(ctx, m.db, project.ID, "deploying")
		cancel()
	}
	runErr := m.track(j.dep, func(ctx context.Context, steps *stepTracker, log *DeploymentLogger) error {
		if err != nil {
			return err
		}
		if j.dep.Kind == db.KindMigrate {
			return m.runMigration(ctx, project, j.dep, steps, log)
		}
		log.Logf("Starting %s deployment #%d for %s (mode=%s, target=%s)", j.req.TriggerType, j.dep.ID, project.Slug, project.DeployMode, target.Name)
		return m.executeDeployment(ctx, project, j, steps, log)
	})
	m.setProjectStatus(j, runErr)
}

// loadStack returns the project as it is deployed on the job's target: the node, branch, folder, and
// Compose name are the target's, and it has a migration command only if the job runs it. It reads the latest settings, which may have changed while queued.
func (m *Manager) loadStack(j *job) (*db.Project, *db.Target, error) {
	project, err := db.GetProjectByID(m.baseCtx, m.db, j.dep.ProjectID)
	if err != nil {
		return nil, nil, fmt.Errorf("load project: %w", err)
	}
	target, err := db.GetTargetByID(m.baseCtx, m.db, j.dep.TargetID)
	if err != nil {
		return nil, nil, fmt.Errorf("load target: %w", err)
	}
	project.NodeID, project.GitBranch = target.NodeID, target.Branch
	project.WorkDir, project.ComposeFile, project.Slug = target.WorkDir, target.ComposeFile, target.ComposeName
	// A rollback never migrates: the command of an older version cannot undo a newer one.
	if j.dep.Kind == db.KindDeploy && (target.MigrateMode != db.MigrateAuto || j.req.TriggerType == "rollback") {
		project.MigrateCommand = ""
	}
	return project, target, nil
}

// track runs one deployment row: it opens the log, then records the status and steps around run.
func (m *Manager) track(dep *db.Deployment, run func(ctx context.Context, steps *stepTracker, log *DeploymentLogger) error) error {
	depLogger, err := NewDeploymentLogger(dep.ID, dep.LogFilePath, m.broker)
	if err != nil {
		if m.logger != nil {
			m.logger.Error("failed to open deployment logger", "deployment_id", dep.ID, "error", err)
		}
		m.markAborted(dep)
		return fmt.Errorf("open deployment log: %w", err)
	}
	defer func() { _ = depLogger.Close() }()

	stateCtx, stateCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = db.UpdateDeploymentStatus(stateCtx, m.db, dep.ID, "running", false)
	stateCancel()

	steps := m.newStepTracker(dep.ID)
	runErr := run(m.baseCtx, steps, depLogger)
	// Close steps before the deployment status, so a client that sees it finished sees final steps.
	steps.finish(runErr)

	finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer finishCancel()
	if runErr != nil {
		depLogger.Logf("ERROR: deployment failed: %v", runErr)
		_ = db.UpdateDeploymentStatus(finishCtx, m.db, dep.ID, "failed", true)
		return runErr
	}
	depLogger.Logf("Deployment #%d completed successfully", dep.ID)
	_ = db.UpdateDeploymentStatus(finishCtx, m.db, dep.ID, "success", true)
	return nil
}

// setProjectStatus reflects a finished deployment on the project, which shows the containers of its
// primary target. Other targets and
// migrations on request do not affect it.
func (m *Manager) setProjectStatus(j *job, runErr error) {
	if j.dep.Kind != db.KindDeploy {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	target, err := db.GetTargetByID(ctx, m.db, j.dep.TargetID)
	if err != nil || !target.IsPrimary {
		return
	}
	status := "error"
	if runErr == nil {
		status = "running"
		if containers, listErr := m.execForNode(target.NodeID).ListContainers(ctx, target.ComposeName); listErr == nil {
			status = docker.DeriveProjectStatus(containers)
		}
	}
	_ = db.UpdateProjectStatus(ctx, m.db, j.dep.ProjectID, status)
}

func (m *Manager) abortTarget(j *job) {
	m.markAborted(j.dep)
	m.setProjectStatus(j, context.Canceled)
}

func (m *Manager) markAborted(dep *db.Deployment) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = db.UpdateDeploymentStatus(ctx, m.db, dep.ID, "failed", true)
	m.broker.Close(dep.ID)
}

func (m *Manager) executeDeployment(ctx context.Context, project *db.Project, j *job, steps *stepTracker, log *DeploymentLogger) error {
	if j.image != "" {
		return m.runImage(ctx, project, j.dep, j.image, steps, log)
	}
	if j.req.TriggerType == "rollback" {
		return m.runRollback(ctx, project, j.dep, j.req, steps, log)
	}

	switch project.DeployMode {
	case "build":
		return m.runBuild(ctx, project, j.dep, steps, log)
	case "pull":
		return m.runPull(ctx, project, j.dep, j.req.ImageTag, steps, log)
	case "upload":
		return m.runUpload(ctx, project, j.dep, j.req.TarPath, steps, log)
	default:
		return fmt.Errorf("unsupported deploy_mode %q", project.DeployMode)
	}
}

// envPairs layers the project's shared values, the target's own values (unless targetID is 0), and overrides.
func (m *Manager) envPairs(ctx context.Context, projectID, targetID int64, overrides map[string]string) ([]docker.EnvPair, error) {
	vars, err := db.ListEnvVars(ctx, m.db, projectID)
	if err != nil {
		return nil, fmt.Errorf("load env vars: %w", err)
	}
	if targetID != 0 {
		own, err := db.ListTargetEnvVars(ctx, m.db, targetID)
		if err != nil {
			return nil, fmt.Errorf("load target env vars: %w", err)
		}
		vars = append(vars, own...)
	}

	byKey := make(map[string]string, len(vars)+len(overrides))
	for _, v := range vars {
		plain, decErr := crypto.Decrypt(v.ValueEnc, m.cfg.MasterKey)
		if decErr != nil {
			return nil, fmt.Errorf("decrypt env var %q: %w", v.Key, decErr)
		}
		byKey[v.Key] = plain
	}
	for k, v := range overrides {
		if v != "" {
			byKey[k] = v
		}
	}

	pairs := make([]docker.EnvPair, 0, len(byKey))
	for k, v := range byKey {
		pairs = append(pairs, docker.EnvPair{Key: k, Value: v})
	}
	return pairs, nil
}

// prepareEnvFile writes the .env of the target that dep deploys to.
func (m *Manager) prepareEnvFile(ctx context.Context, project *db.Project, dep *db.Deployment, overrides map[string]string, log *DeploymentLogger) error {
	pairs, err := m.envPairs(ctx, project.ID, dep.TargetID, overrides)
	if err != nil {
		return err
	}
	destPath, err := m.execForNode(project.NodeID).WriteEnvFile(ctx, project.WorkDir, pairs)
	if err != nil {
		return fmt.Errorf("write .env file: %w", err)
	}
	if log != nil {
		log.Logf("Injected %d environment variable(s) into %s", len(pairs), destPath)
	}
	return nil
}

func snapshotImageTag(slug string, deploymentID int64) string {
	return fmt.Sprintf("dockpilot-%s:dep-%d", slug, deploymentID)
}

func isSnapshotImageTag(ref string) bool {
	return strings.HasPrefix(ref, "dockpilot-") && strings.Contains(ref, ":dep-")
}
