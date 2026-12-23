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

// ErrInvalidDeployRequest indicates the trigger/mode combination or inputs are invalid.
var ErrInvalidDeployRequest = errors.New("invalid deployment request")

// DeployRequest specifies parameters to enqueue a deployment job.
type DeployRequest struct {
	ProjectID                  int64
	TriggerType                string // manual | webhook | upload | rollback
	ImageTag                   string
	CommitHash                 string
	CommitMessage              string
	TarPath                    string
	RollbackTargetDeploymentID int64
}

// Manager coordinates per-project serialized deployment queues, concurrency limits, and recovery.
type Manager struct {
	db     *sql.DB
	cfg    *config.Config
	exec   executor.Executor
	logger *slog.Logger
	broker *LogBroker

	sem          chan struct{}
	verifyWindow time.Duration

	projectLocksMu sync.Mutex
	projectLocks   map[int64]*sync.Mutex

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
		projectLocks: make(map[int64]*sync.Mutex),
		baseCtx:      baseCtx,
		cancel:       cancel,
	}
}

func (m *Manager) execForNode(nodeID int64) executor.Executor {
	if nodeID <= 1 {
		return m.exec
	}
	if resolver, ok := m.exec.(executor.NodeResolver); ok {
		return resolver.ForNode(nodeID)
	}
	return m.exec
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

// Enqueue validates req, creates a pending deployment record, and dispatches execution asynchronously.
func (m *Manager) Enqueue(ctx context.Context, req DeployRequest) (*db.Deployment, error) {
	project, err := db.GetProjectByID(ctx, m.db, req.ProjectID)
	if err != nil {
		return nil, err
	}

	if err := validateDeployRequest(project, req); err != nil {
		return nil, err
	}

	dep, err := db.CreateDeployment(ctx, m.db, &db.Deployment{
		ProjectID:     project.ID,
		TriggerType:   req.TriggerType,
		DeployMode:    project.DeployMode,
		CommitHash:    req.CommitHash,
		CommitMessage: req.CommitMessage,
		ImageTag:      req.ImageTag,
		Status:        "pending",
	})
	if err != nil {
		return nil, err
	}

	logPath := filepath.Join(m.cfg.DataDir, "logs", fmt.Sprintf("deployment-%d.log", dep.ID))
	if err := os.MkdirAll(filepath.Dir(logPath), 0o750); err != nil {
		return nil, fmt.Errorf("create deployment logs dir: %w", err)
	}
	if err := db.SetDeploymentLogFilePath(ctx, m.db, dep.ID, logPath); err != nil {
		return nil, err
	}
	dep.LogFilePath = logPath

	m.wg.Add(1)
	go m.runJob(project, dep, req)

	return dep, nil
}

func validateDeployRequest(project *db.Project, req DeployRequest) error {
	switch req.TriggerType {
	case "manual", "webhook":
		if project.DeployMode != "build" && project.DeployMode != "pull" {
			return fmt.Errorf("%w: trigger %q requires build or pull deploy_mode", ErrInvalidDeployRequest, req.TriggerType)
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

func (m *Manager) projectLock(projectID int64) *sync.Mutex {
	m.projectLocksMu.Lock()
	defer m.projectLocksMu.Unlock()

	mu, ok := m.projectLocks[projectID]
	if !ok {
		mu = &sync.Mutex{}
		m.projectLocks[projectID] = mu
	}
	return mu
}

func (m *Manager) runJob(project *db.Project, dep *db.Deployment, req DeployRequest) {
	defer m.wg.Done()

	// Ensure any uploaded tarball is always removed even if canceled before mode_upload runs.
	if req.TarPath != "" {
		defer func() { _ = os.Remove(req.TarPath) }()
	}

	projMu := m.projectLock(project.ID)
	projMu.Lock()
	defer projMu.Unlock()

	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem }()
	case <-m.baseCtx.Done():
		m.markAborted(project.ID, dep)
		return
	}

	depLogger, err := NewDeploymentLogger(dep.ID, dep.LogFilePath, m.broker)
	if err != nil {
		if m.logger != nil {
			m.logger.Error("failed to open deployment logger", "deployment_id", dep.ID, "error", err)
		}
		m.markAborted(project.ID, dep)
		return
	}
	defer func() { _ = depLogger.Close() }()

	stateCtx, stateCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = db.UpdateDeploymentStatus(stateCtx, m.db, dep.ID, "running", false)
	_ = db.UpdateProjectStatus(stateCtx, m.db, project.ID, "deploying")
	stateCancel()

	// Reload latest project configuration in case it changed while queued.
	latestProj, loadErr := db.GetProjectByID(m.baseCtx, m.db, project.ID)
	if loadErr == nil {
		project = latestProj
	}

	depLogger.Logf("Starting %s deployment #%d for %s (mode=%s)", req.TriggerType, dep.ID, project.Slug, project.DeployMode)

	steps := m.newStepTracker(dep.ID)
	execErr := m.executeDeployment(m.baseCtx, project, dep, req, steps, depLogger)
	// Close steps before the deployment status, so a client that sees it finished sees final steps.
	steps.finish(execErr)

	finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer finishCancel()

	if execErr != nil {
		depLogger.Logf("ERROR: deployment failed: %v", execErr)
		_ = db.UpdateDeploymentStatus(finishCtx, m.db, dep.ID, "failed", true)
		_ = db.UpdateProjectStatus(finishCtx, m.db, project.ID, "error")
		return
	}

	depLogger.Logf("Deployment #%d completed successfully", dep.ID)
	_ = db.UpdateDeploymentStatus(finishCtx, m.db, dep.ID, "success", true)

	projStatus := "running"
	if containers, listErr := m.execForNode(project.NodeID).ListContainers(finishCtx, project.Slug); listErr == nil {
		projStatus = docker.DeriveProjectStatus(containers)
	}
	_ = db.UpdateProjectStatus(finishCtx, m.db, project.ID, projStatus)
}

func (m *Manager) markAborted(projectID int64, dep *db.Deployment) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = db.UpdateDeploymentStatus(ctx, m.db, dep.ID, "failed", true)
	_ = db.UpdateProjectStatus(ctx, m.db, projectID, "error")
	m.broker.Close(dep.ID)
}

func (m *Manager) executeDeployment(ctx context.Context, project *db.Project, dep *db.Deployment, req DeployRequest, steps *stepTracker, log *DeploymentLogger) error {
	if req.TriggerType == "rollback" {
		return m.runRollback(ctx, project, dep, req, steps, log)
	}

	switch project.DeployMode {
	case "build":
		return m.runBuild(ctx, project, dep, steps, log)
	case "pull":
		return m.runPull(ctx, project, dep, req.ImageTag, steps, log)
	case "upload":
		return m.runUpload(ctx, project, dep, req.TarPath, steps, log)
	default:
		return fmt.Errorf("unsupported deploy_mode %q", project.DeployMode)
	}
}

func (m *Manager) prepareEnvFile(ctx context.Context, project *db.Project, overrides map[string]string, log *DeploymentLogger) error {
	vars, err := db.ListEnvVars(ctx, m.db, project.ID)
	if err != nil {
		return fmt.Errorf("load env vars: %w", err)
	}
	// Deployments run on the primary target, whose own values win over the shared ones.
	targets, err := db.ListTargets(ctx, m.db, project.ID)
	if err != nil {
		return fmt.Errorf("load targets: %w", err)
	}
	if len(targets) > 0 && targets[0].IsPrimary {
		own, err := db.ListTargetEnvVars(ctx, m.db, targets[0].ID)
		if err != nil {
			return fmt.Errorf("load target env vars: %w", err)
		}
		vars = append(vars, own...)
	}

	byKey := make(map[string]string, len(vars)+len(overrides))
	for _, v := range vars {
		plain, decErr := crypto.Decrypt(v.ValueEnc, m.cfg.MasterKey)
		if decErr != nil {
			return fmt.Errorf("decrypt env var %q: %w", v.Key, decErr)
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
