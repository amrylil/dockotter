package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
)

// releaseBuild is the image build that the target deployments of one release wait for.
type releaseBuild struct {
	dep  *db.Deployment
	done chan struct{}
	// Set before done is closed.
	image string
	err   error
}

// EnqueueRelease starts one deployment per target selected by req, all shipping the same version.
// If the image is built on the panel, the build is the first deployment returned.
func (m *Manager) EnqueueRelease(ctx context.Context, req DeployRequest) ([]db.Deployment, error) {
	project, err := db.GetProjectByID(ctx, m.db, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if err := validateDeployRequest(project, req); err != nil {
		return nil, err
	}

	release := &db.Release{
		ProjectID: project.ID, TriggerType: req.TriggerType, Branch: req.Branch,
		CommitHash: req.CommitHash, CommitMessage: req.CommitMessage, ImageTag: req.ImageTag,
	}
	if req.TriggerType == "rollback" && req.RollbackTargetDeploymentID > 0 {
		return m.enqueueRollback(ctx, project, release, req)
	}

	targets, err := m.selectTargets(ctx, project, req)
	if err != nil {
		return nil, err
	}
	release.Branch = targets[0].Branch

	build := false
	if project.DeployMode == "build" && req.TriggerType != "rollback" {
		if build, err = m.buildsOnPanel(ctx, project); err != nil {
			return nil, err
		}
		if !build && len(targets) > 1 {
			return nil, fmt.Errorf("%w: deploying to %d targets at once needs a registry; choose one and set the image reference in the project settings", ErrInvalidDeployRequest, len(targets))
		}
	}

	jobs := make([]*job, 0, len(targets))
	for _, t := range targets {
		jobs = append(jobs, newJob(project, t.ID, release, req))
	}
	return m.start(ctx, project, release, jobs, build)
}

// selectTargets returns the targets req names, or every target that follows its branch.
func (m *Manager) selectTargets(ctx context.Context, project *db.Project, req DeployRequest) ([]db.Target, error) {
	targets, err := db.ListTargets(ctx, m.db, project.ID)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("%w: project has no targets", ErrInvalidDeployRequest)
	}
	// An upload carries one image for one server, and an explicit rollback tag has no target of its own.
	if req.TriggerType == "upload" || req.TriggerType == "rollback" {
		return targets[:1], nil
	}

	var selected []db.Target
	if len(req.TargetIDs) > 0 {
		for _, t := range targets {
			if slices.Contains(req.TargetIDs, t.ID) {
				selected = append(selected, t)
			}
		}
		for _, id := range req.TargetIDs {
			if !slices.ContainsFunc(selected, func(t db.Target) bool { return t.ID == id }) {
				return nil, fmt.Errorf("%w: target #%d does not belong to this project", ErrInvalidDeployRequest, id)
			}
		}
		for _, t := range selected {
			if t.Branch != selected[0].Branch || (req.Branch != "" && t.Branch != req.Branch) {
				return nil, fmt.Errorf("%w: all targets of one deployment must follow the same branch", ErrInvalidDeployRequest)
			}
		}
		return selected, nil
	}

	branch := req.Branch
	if branch == "" {
		branch = targets[0].Branch
	}
	for _, t := range targets {
		if t.Branch == branch {
			selected = append(selected, t)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%w %q", ErrNoTargetForBranch, branch)
	}
	return selected, nil
}

// buildsOnPanel reports whether the project builds once on the panel and ships through a registry.
// Without a registry, the image is built where it runs.
func (m *Manager) buildsOnPanel(ctx context.Context, project *db.Project) (bool, error) {
	if project.RegistryID <= 0 {
		return false, nil
	}
	reg, err := db.GetRegistryByID(ctx, m.db, project.RegistryID)
	if err != nil {
		return false, fmt.Errorf("load registry: %w", err)
	}
	switch {
	case reg.PushUser == "" || reg.PushTokenEnc == "":
		return false, fmt.Errorf("%w: registry %s has no push login", ErrInvalidDeployRequest, reg.Name)
	case strings.TrimSpace(project.ImageRef) == "":
		return false, fmt.Errorf("%w: image_ref is required to push the image", ErrInvalidDeployRequest)
	case strings.TrimSpace(project.GitRepoURL) == "":
		return false, fmt.Errorf("%w: git_repo_url is required to build on the panel", ErrInvalidDeployRequest)
	}
	return true, nil
}

// enqueueRollback takes the target of one earlier deployment back to what that deployment shipped.
func (m *Manager) enqueueRollback(ctx context.Context, project *db.Project, release *db.Release, req DeployRequest) ([]db.Deployment, error) {
	source, err := db.GetDeploymentByID(ctx, m.db, req.RollbackTargetDeploymentID)
	if err != nil {
		return nil, err
	}
	if source.ProjectID != project.ID || source.Kind != db.KindDeploy {
		return nil, fmt.Errorf("%w: deployment #%d cannot be rolled back to", ErrInvalidDeployRequest, source.ID)
	}
	if source.TargetID == 0 {
		return nil, fmt.Errorf("%w: the target of deployment #%d was deleted", ErrInvalidDeployRequest, source.ID)
	}
	if source.ReleaseID != 0 && req.ImageTag == "" {
		shipped, err := db.GetReleaseByID(ctx, m.db, source.ReleaseID)
		if err != nil {
			return nil, err
		}
		inheritRelease(release, shipped)
	}
	if project.DeployMode == "pull" && req.ImageTag == "" && release.Image == "" && !db.ValidImageTag(source.ImageTag) {
		return nil, fmt.Errorf("%w: deployment #%d did not record an image tag, so its version is unknown; roll back with an explicit image_tag", ErrInvalidDeployRequest, source.ID)
	}
	return m.start(ctx, project, release, []*job{newJob(project, source.TargetID, release, req)}, false)
}

// RollbackRelease takes every target that runs or ran a release successfully back to it.
// Targets whose version was not recorded are left alone.
func (m *Manager) RollbackRelease(ctx context.Context, releaseID int64) ([]db.Deployment, error) {
	shipped, err := db.GetReleaseByID(ctx, m.db, releaseID)
	if err != nil {
		return nil, err
	}
	project, err := db.GetProjectByID(ctx, m.db, shipped.ProjectID)
	if err != nil {
		return nil, err
	}
	sources := shipped.Restorable(project.DeployMode)
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: no target of this release was deployed successfully with a recorded version", ErrInvalidDeployRequest)
	}
	release := &db.Release{ProjectID: project.ID, TriggerType: "rollback"}
	inheritRelease(release, shipped)
	jobs := make([]*job, 0, len(sources))
	for _, source := range sources {
		jobs = append(jobs, newJob(project, source.TargetID, release, DeployRequest{
			ProjectID: project.ID, TriggerType: "rollback", RollbackTargetDeploymentID: source.ID,
		}))
	}
	return m.start(ctx, project, release, jobs, false)
}

func inheritRelease(release, shipped *db.Release) {
	release.Branch, release.Image, release.ComposeEnc = shipped.Branch, shipped.Image, shipped.ComposeEnc
	release.CommitHash, release.CommitMessage = shipped.CommitHash, shipped.CommitMessage
}

// RetryRelease repeats a release on the targets where it failed, without touching the others.
// The image is rebuilt only if it never reached the registry.
func (m *Manager) RetryRelease(ctx context.Context, releaseID int64) ([]db.Deployment, error) {
	// Held from choosing the targets until their jobs are recorded, so a second click finds nothing left.
	m.enqueueMu.Lock()
	defer m.enqueueMu.Unlock()

	release, err := db.GetReleaseByID(ctx, m.db, releaseID)
	if err != nil {
		return nil, err
	}
	project, err := db.GetProjectByID(ctx, m.db, release.ProjectID)
	if err != nil {
		return nil, err
	}
	latest, err := db.LatestDeploymentIDs(ctx, m.db, project.ID)
	if err != nil {
		return nil, err
	}
	failed := release.Retryable(latest)
	if len(failed) == 0 {
		return nil, ErrNothingToRetry
	}

	build := release.Image == "" && slices.ContainsFunc(release.Deployments, func(d db.Deployment) bool { return d.Kind == db.KindBuild })
	if build {
		if ok, err := m.buildsOnPanel(ctx, project); err != nil {
			return nil, err
		} else if !ok {
			return nil, fmt.Errorf("%w: the project no longer has a registry; start a new deployment", ErrInvalidDeployRequest)
		}
	}
	if release.Image == "" && failed[0].DeployMode != project.DeployMode {
		return nil, fmt.Errorf("%w: the deploy mode of the project has changed; start a new deployment", ErrInvalidDeployRequest)
	}
	jobs := make([]*job, 0, len(failed))
	for _, d := range failed {
		j := newJob(project, d.TargetID, release, DeployRequest{ProjectID: project.ID, TriggerType: d.TriggerType, ImageTag: release.ImageTag})
		j.dep.DeployMode = d.DeployMode
		jobs = append(jobs, j)
	}
	return m.startLocked(ctx, project, release, jobs, build)
}

func newJob(project *db.Project, targetID int64, release *db.Release, req DeployRequest) *job {
	imageTag := req.ImageTag
	if release.Image != "" {
		imageTag = displayImage(release.Image)
	}
	return &job{req: req, image: release.Image, dep: &db.Deployment{
		ProjectID: project.ID, TargetID: targetID, Kind: db.KindDeploy, TriggerType: req.TriggerType, DeployMode: project.DeployMode,
		CommitHash: release.CommitHash, CommitMessage: release.CommitMessage, ImageTag: imageTag,
	}}
}

// displayImage drops the digest that pins a release image.
func displayImage(pinned string) string {
	name, _, _ := strings.Cut(pinned, "@")
	return name
}

func (m *Manager) start(ctx context.Context, project *db.Project, release *db.Release, jobs []*job, build bool) ([]db.Deployment, error) {
	m.enqueueMu.Lock()
	defer m.enqueueMu.Unlock()
	return m.startLocked(ctx, project, release, jobs, build)
}

// startLocked records the deployments and queues their jobs. enqueueMu keeps both in the same order,
// so a target never ends up on an older release than the last one requested.
func (m *Manager) startLocked(ctx context.Context, project *db.Project, release *db.Release, jobs []*job, build bool) ([]db.Deployment, error) {
	var rows []*db.Deployment
	var rb *releaseBuild
	if build {
		rb = &releaseBuild{done: make(chan struct{}), dep: &db.Deployment{
			ProjectID: project.ID, Kind: db.KindBuild, TriggerType: release.TriggerType, DeployMode: project.DeployMode,
			CommitHash: release.CommitHash, CommitMessage: release.CommitMessage,
		}}
		rows = append(rows, rb.dep)
	}
	for _, j := range jobs {
		j.build = rb
		rows = append(rows, j.dep)
	}

	var err error
	if release.ID == 0 {
		err = db.CreateRelease(ctx, m.db, release, rows)
	} else {
		err = db.AddDeployments(ctx, m.db, release.ID, rows)
	}
	if err != nil {
		return nil, err
	}

	// The rows exist now, so every job must run even if the request that asked for them is gone.
	result := make([]db.Deployment, 0, len(rows))
	for _, row := range rows {
		m.prepareLogFile(row)
		if stored, err := db.GetDeploymentByID(context.WithoutCancel(ctx), m.db, row.ID); err == nil {
			result = append(result, *stored)
		} else {
			result = append(result, *row)
		}
	}
	if rb != nil {
		m.wg.Add(1)
		go m.runBuildJob(project.ID, release, rb, m.queue.join(fmt.Sprintf("build:%d", project.ID)))
	}
	for _, j := range jobs {
		m.wg.Add(1)
		go m.runJob(j, m.queue.join(fmt.Sprintf("target:%d", j.dep.TargetID)))
	}
	return result, nil
}

func (m *Manager) runBuildJob(projectID int64, release *db.Release, rb *releaseBuild, t turn) {
	defer m.wg.Done()
	defer close(rb.done)
	defer t.leave()

	rb.err = errors.New("the server is shutting down")
	if t.wait(m.baseCtx) != nil || !m.acquireSlot() {
		m.markAborted(rb.dep)
		return
	}
	defer m.releaseSlot()

	rb.err = m.track(rb.dep, func(ctx context.Context, steps *stepTracker, log *DeploymentLogger) error {
		project, err := db.GetProjectByID(ctx, m.db, projectID)
		if err != nil {
			return fmt.Errorf("load project: %w", err)
		}
		rb.image, err = m.buildRelease(ctx, project, release, rb.dep, steps, log)
		return err
	})
}

// buildRelease builds the release's commit on the panel, pushes it, and returns the pinned image.
func (m *Manager) buildRelease(ctx context.Context, project *db.Project, release *db.Release, dep *db.Deployment, steps *stepTracker, log *DeploymentLogger) (string, error) {
	log.Logf("Building %s once for this release", project.Slug)
	exec := m.exec
	if resolver, ok := exec.(executor.NodeResolver); ok {
		exec = resolver.ForNode(1)
	}
	builder, ok := exec.(executor.ImageBuilder)
	if !ok {
		return "", errors.New("this panel cannot build images")
	}
	steps.plan(stepRegistryLogin, stepGitSync, stepBuild, stepPush)

	// Checked first, because a build may take minutes only to fail at the push.
	steps.begin(stepRegistryLogin)
	reg, err := db.GetRegistryByID(ctx, m.db, project.RegistryID)
	if err != nil {
		return "", fmt.Errorf("load registry: %w", err)
	}
	token, err := crypto.Decrypt(reg.PushTokenEnc, m.cfg.MasterKey)
	if err != nil {
		return "", fmt.Errorf("decrypt push token: %w", err)
	}
	auth := docker.RegistryAuth{Host: reg.Host, Username: reg.PushUser, Password: token}
	log.Logf("Logging into registry %s as %s", auth.Host, auth.Username)
	if err := exec.RegistryLogin(ctx, auth); err != nil {
		return "", err
	}

	steps.begin(stepGitSync)
	gitToken := ""
	if project.GitTokenEnc != "" {
		if gitToken, err = crypto.Decrypt(project.GitTokenEnc, m.cfg.MasterKey); err != nil {
			return "", fmt.Errorf("decrypt git token: %w", err)
		}
	}
	workDir := filepath.Join(m.cfg.DataDir, "builds", fmt.Sprintf("project-%d", project.ID))
	source, err := builder.GitExport(ctx, gitrepo.SyncSpec{
		WorkDir: workDir, RepoURL: strings.TrimSpace(project.GitRepoURL), Branch: release.Branch, Token: gitToken,
	}, release.CommitHash, log.Log)
	if err != nil {
		return "", err
	}
	log.Logf("Checked out commit %s (%s)", shortHash(source.CommitHash), source.CommitMessage)

	composeEnc := ""
	if project.ComposeFromGit {
		compose, err := readRepoCompose(workDir, project.ComposeFile)
		if err != nil {
			return "", err
		}
		if composeEnc, err = crypto.Encrypt(compose, m.cfg.MasterKey); err != nil {
			return "", fmt.Errorf("encrypt Compose file: %w", err)
		}
	}

	steps.begin(stepBuild)
	repository, _ := docker.SplitImageRef(project.ImageRef)
	tag := shortHash(source.CommitHash)
	ref := repository + ":" + tag
	// Only the shared values: the image is the same for every target.
	env, err := m.envPairs(ctx, project.ID, 0, map[string]string{"IMAGE_TAG": tag})
	if err != nil {
		return "", err
	}
	if err := builder.BuildImage(ctx, docker.BuildSpec{
		Name: "dockpilot-build-" + project.Slug, WorkDir: workDir, ComposeFile: project.ComposeFile, Env: env, Ref: ref,
	}, log.Log); err != nil {
		return "", err
	}

	steps.begin(stepPush)
	log.Logf("Pushing %s", ref)
	digest, err := builder.PushImage(ctx, ref, auth, log.Log)
	if err != nil {
		return "", fmt.Errorf("push image: %w", err)
	}

	image := ref + "@" + digest
	if err := db.SetReleaseBuild(ctx, m.db, release.ID, image, source.CommitHash, source.CommitMessage, composeEnc); err != nil {
		return "", err
	}
	if err := db.SetReleaseDeploymentVersion(ctx, m.db, release.ID, source.CommitHash, source.CommitMessage, ref); err != nil {
		return "", err
	}
	return image, nil
}

// runImage deploys a release image that was built on the panel to one target.
func (m *Manager) runImage(ctx context.Context, project *db.Project, dep *db.Deployment, image string, steps *stepTracker, log *DeploymentLogger) error {
	exec := m.execForNode(project.NodeID)
	before := []string{stepRegistryLogin, stepEnv, stepPull}
	if project.ComposeFromGit {
		before = []string{stepRegistryLogin, stepCompose, stepEnv, stepPull}
	}
	steps.plan(startSteps(project, before...)...)

	auth, err := m.registryLogin(ctx, exec, project, steps, log)
	if err != nil {
		return err
	}
	// Until the new version starts, only this deployment uses the new file.
	staged, err := m.stageCompose(ctx, exec, project, dep, steps, log)
	if err != nil {
		return err
	}

	steps.begin(stepEnv)
	_, tag := docker.SplitImageRef(image)
	// Also set as IMAGE_TAG, for Compose files that use it instead of a fixed tag.
	if err := m.prepareEnvFile(ctx, project, dep, map[string]string{"IMAGE_TAG": tag}, log); err != nil {
		return err
	}

	steps.begin(stepPull)
	names, err := releaseImageNames(ctx, exec, staged, image)
	if err != nil {
		return err
	}
	log.Logf("Pulling %s", image)
	if err := exec.PullImage(ctx, image, auth, log.Log); err != nil {
		return fmt.Errorf("pull image: %w", err)
	}
	var running []docker.ContainerInfo
	if err := m.withImage(ctx, exec, project, image, names, log, func() (err error) {
		if err := m.migrateBeforeUp(ctx, exec, staged, nil, steps, log); err != nil {
			return err
		}
		if staged != project {
			if err := applyCompose(ctx, exec, project, log); err != nil {
				return err
			}
		}
		running, err = m.composeUp(ctx, exec, project, true, nil, steps, log)
		return err
	}); err != nil {
		return err
	}
	return m.verify(ctx, exec, project, running, steps, log)
}

// releaseImageNames returns the names under which the project's Compose file uses a release image.
func releaseImageNames(ctx context.Context, exec executor.Executor, project *db.Project, image string) ([]string, error) {
	images, err := exec.ListComposeImages(ctx, project)
	if err != nil {
		return nil, err
	}
	repository, _ := docker.SplitImageRef(image)
	var names []string
	for _, ref := range images {
		if docker.SameRepository(ref, repository) && !strings.Contains(ref, "@") && !slices.Contains(names, ref) {
			names = append(names, ref)
		}
	}
	// Starting the stack anyway would report success while the old version keeps running.
	if len(names) == 0 {
		return nil, fmt.Errorf("%s in %s does not use this image; set image: %s:latest on its service", project.ComposeFile, project.WorkDir, repository)
	}
	return names, nil
}

// withImage points the image names of the Compose file at image while run uses them. Another target
// on the same node may use the same names for a different version, so only one does this at a time.
func (m *Manager) withImage(ctx context.Context, exec executor.Executor, project *db.Project, image string, names []string, log *DeploymentLogger, run func() error) error {
	t := m.queue.join(fmt.Sprintf("image-names:%d", project.NodeID))
	defer t.leave()
	if err := t.wait(ctx); err != nil {
		return err
	}
	for _, name := range names {
		if err := exec.TagImage(ctx, image, name); err != nil {
			return fmt.Errorf("tag image %s -> %s: %w", image, name, err)
		}
		log.Logf("Pointed %s at %s", name, displayImage(image))
	}
	return run()
}
