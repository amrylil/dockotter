package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Deployment kinds.
const (
	// KindDeploy rows deploy to one target.
	KindDeploy = "deploy"
	// KindBuild rows build a release's image on the panel, before its targets deploy it.
	KindBuild = "build"
	// KindMigrate rows run a target's database migration on request, without deploying.
	KindMigrate = "migrate"
)

var imageTagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// ValidImageTag reports whether tag can follow the colon of an image reference.
func ValidImageTag(tag string) bool { return imageTagPattern.MatchString(tag) }

// Release is one push or deploy click. It groups the deployments it started.
type Release struct {
	ID            int64  `json:"id"` // 0 stands for a deployment older than releases
	ProjectID     int64  `json:"project_id"`
	TriggerType   string `json:"trigger_type"`
	Branch        string `json:"branch,omitempty"`
	CommitHash    string `json:"commit_hash,omitempty"`
	CommitMessage string `json:"commit_message,omitempty"`
	ImageTag      string `json:"image_tag,omitempty"`
	Image         string `json:"image,omitempty"`
	// ComposeEnc is the encrypted Compose file the release ships, or empty. ListReleases leaves it out.
	ComposeEnc string    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
	// Deployments is ordered oldest first and holds every attempt.
	Deployments []Deployment `json:"deployments"`
}

const releaseSelect = `
	SELECT id, project_id, trigger_type, branch, commit_hash, commit_message, image_tag, image, created_at
	FROM releases
`

func scanRelease(scanner rowScanner) (*Release, error) {
	var r Release
	var createdAtRaw string
	if err := scanner.Scan(
		&r.ID, &r.ProjectID, &r.TriggerType, &r.Branch, &r.CommitHash, &r.CommitMessage, &r.ImageTag, &r.Image, &createdAtRaw,
	); err != nil {
		return nil, err
	}
	r.CreatedAt = parseSQLiteTime(createdAtRaw)
	return &r, nil
}

// CreateRelease records r and its first deployments in one transaction, filling in their IDs.
func CreateRelease(ctx context.Context, database *sql.DB, r *Release, deployments []*Deployment) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create release tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO releases (project_id, trigger_type, branch, commit_hash, commit_message, image_tag, image, compose_enc)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ProjectID, r.TriggerType, r.Branch, r.CommitHash, r.CommitMessage, r.ImageTag, r.Image, r.ComposeEnc)
	if err != nil {
		return fmt.Errorf("create release: %w", err)
	}
	if r.ID, err = res.LastInsertId(); err != nil {
		return fmt.Errorf("read inserted release id: %w", err)
	}
	if err := insertDeployments(ctx, tx, r.ID, deployments); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create release tx: %w", err)
	}
	return nil
}

// AddDeployments records further attempts in an existing release, filling in their IDs.
func AddDeployments(ctx context.Context, database *sql.DB, releaseID int64, deployments []*Deployment) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin add deployments tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertDeployments(ctx, tx, releaseID, deployments); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit add deployments tx: %w", err)
	}
	return nil
}

func insertDeployments(ctx context.Context, tx *sql.Tx, releaseID int64, deployments []*Deployment) error {
	for _, d := range deployments {
		d.ReleaseID = releaseID
		d.Kind = defaultString(d.Kind, KindDeploy)
		d.Status = defaultString(d.Status, "pending")
		res, err := tx.ExecContext(ctx, `
			INSERT INTO deployments (
				project_id, kind, trigger_type, deploy_mode,
				commit_hash, commit_message, image_tag,
				status, log_file_path, release_id, target_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0))
		`,
			d.ProjectID, d.Kind, d.TriggerType, d.DeployMode,
			d.CommitHash, d.CommitMessage, d.ImageTag,
			d.Status, d.LogFilePath, releaseID, d.TargetID,
		)
		if err != nil {
			return fmt.Errorf("create deployment: %w", err)
		}
		if d.ID, err = res.LastInsertId(); err != nil {
			return fmt.Errorf("read inserted deployment id: %w", err)
		}
	}
	return nil
}

// GetReleaseByID returns a release with its deployments, or ErrNotFound.
func GetReleaseByID(ctx context.Context, database *sql.DB, id int64) (*Release, error) {
	r, err := scanRelease(database.QueryRowContext(ctx, releaseSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get release by id: %w", err)
	}
	if err := database.QueryRowContext(ctx, `SELECT compose_enc FROM releases WHERE id = ?`, id).Scan(&r.ComposeEnc); err != nil {
		return nil, fmt.Errorf("get release compose file: %w", err)
	}
	r.Deployments, err = queryDeployments(ctx, database, `WHERE release_id = ? ORDER BY id ASC`, id)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// SetReleaseBuild records what a release ships: the image built for it, the commit it was built from,
// and the encrypted Compose file of that commit, if the project sends it.
func SetReleaseBuild(ctx context.Context, database *sql.DB, id int64, image, commitHash, commitMessage, composeEnc string) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE releases SET image = ?, commit_hash = ?, commit_message = ?, compose_enc = ? WHERE id = ?
	`, image, commitHash, commitMessage, composeEnc, id); err != nil {
		return fmt.Errorf("set release build: %w", err)
	}
	return nil
}

// SetReleaseDeploymentVersion shows the version just built on the release's deployments that have not finished.
func SetReleaseDeploymentVersion(ctx context.Context, database *sql.DB, releaseID int64, commitHash, commitMessage, imageTag string) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE deployments SET commit_hash = ?, commit_message = ?, image_tag = ?
		WHERE release_id = ? AND status IN ('pending', 'running')
	`, commitHash, commitMessage, imageTag, releaseID); err != nil {
		return fmt.Errorf("set release deployment version: %w", err)
	}
	return nil
}

// ListReleases returns a page of releases with all their deployments, most recently active first,
// plus the total count. A deployment older than releases is returned as a release of its own with ID 0.
func ListReleases(ctx context.Context, database *sql.DB, projectID int64, limit, offset int) ([]Release, int, error) {
	const group = `COALESCE(release_id, -id)`
	var total int
	if err := database.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT `+group+`) FROM deployments WHERE project_id = ?
	`, projectID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count releases: %w", err)
	}

	deployments, err := queryDeployments(ctx, database, `
		WHERE project_id = ? AND `+group+` IN (
			SELECT `+group+` FROM deployments WHERE project_id = ?
			GROUP BY `+group+` ORDER BY MAX(id) DESC LIMIT ? OFFSET ?
		)
		ORDER BY MAX(id) OVER (PARTITION BY `+group+`) DESC, id ASC
	`, projectID, projectID, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	releases := make([]Release, 0)
	var ids []any
	for _, d := range deployments {
		last := len(releases) - 1
		if last < 0 || d.ReleaseID == 0 || releases[last].ID != d.ReleaseID {
			releases = append(releases, Release{
				ID: d.ReleaseID, ProjectID: d.ProjectID, TriggerType: d.TriggerType,
				CommitHash: d.CommitHash, CommitMessage: d.CommitMessage, CreatedAt: d.StartedAt,
			})
			last++
			if d.ReleaseID != 0 {
				ids = append(ids, d.ReleaseID)
			}
		}
		releases[last].Deployments = append(releases[last].Deployments, d)
	}
	if len(ids) == 0 {
		return releases, total, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := database.QueryContext(ctx, releaseSelect+` WHERE id IN (`+placeholders+`)`, ids...)
	if err != nil {
		return nil, 0, fmt.Errorf("list releases: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		r, err := scanRelease(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan release: %w", err)
		}
		for i := range releases {
			if releases[i].ID == r.ID {
				r.Deployments = releases[i].Deployments
				releases[i] = *r
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate releases: %w", err)
	}
	return releases, total, nil
}

// LatestDeploymentIDs returns the newest deployment ID of every target of a project.
func LatestDeploymentIDs(ctx context.Context, database *sql.DB, projectID int64) (map[int64]int64, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT target_id, MAX(id) FROM deployments
		WHERE project_id = ? AND target_id IS NOT NULL AND kind = ?
		GROUP BY target_id
	`, projectID, KindDeploy)
	if err != nil {
		return nil, fmt.Errorf("list latest deployments: %w", err)
	}
	defer func() { _ = rows.Close() }()
	latest := make(map[int64]int64)
	for rows.Next() {
		var targetID, id int64
		if err := rows.Scan(&targetID, &id); err != nil {
			return nil, fmt.Errorf("scan latest deployment: %w", err)
		}
		latest[targetID] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest deployments: %w", err)
	}
	return latest, nil
}

// CurrentDeployment returns the deployment whose version is on a target: the newest one that got as far
// as starting its containers, even if they failed afterwards. It returns ErrNotFound if there is none.
func CurrentDeployment(ctx context.Context, database *sql.DB, targetID int64) (*Deployment, error) {
	// Deployments older than steps have none, so their success counts.
	found, err := queryDeployments(ctx, database, `
		WHERE target_id = ? AND kind = ? AND (status = 'success' OR EXISTS (
			SELECT 1 FROM deployment_steps s
			WHERE s.deployment_id = deployments.id AND s.name = 'up' AND s.started_at IS NOT NULL
		))
		ORDER BY id DESC LIMIT 1
	`, targetID, KindDeploy)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, ErrNotFound
	}
	return &found[0], nil
}

// Retryable returns the failed deployments that can be repeated with exactly what the release shipped.
// latest comes from LatestDeploymentIDs: a target that has since been given another version is left
// out, because retrying would take it back to the older one.
func (r *Release) Retryable(latest map[int64]int64) []Deployment {
	var failed []Deployment
	built := r.Image != ""
	for _, d := range r.Deployments {
		if d.Kind == KindBuild {
			built = true
		}
	}
	for _, d := range r.Deployments {
		pulled := d.DeployMode == "pull" && d.TriggerType != "rollback"
		if d.Kind == KindDeploy && d.Status == "failed" && d.TargetID != 0 && latest[d.TargetID] == d.ID && (built || pulled) {
			failed = append(failed, d)
		}
	}
	return failed
}

// Succeeded returns the latest successful deployment of each target that still exists.
func (r *Release) Succeeded() []Deployment {
	var succeeded []Deployment
	byTarget := make(map[int64]int)
	for _, d := range r.Deployments {
		if d.Kind != KindDeploy || d.Status != "success" || d.TargetID == 0 {
			continue
		}
		if i, seen := byTarget[d.TargetID]; seen {
			succeeded[i] = d
			continue
		}
		byTarget[d.TargetID] = len(succeeded)
		succeeded = append(succeeded, d)
	}
	return succeeded
}

// Restorable returns the deployments of Succeeded that a rollback can bring back in the project's
// current deploy mode. In pull mode, that takes the image or tag that was deployed.
func (r *Release) Restorable(deployMode string) []Deployment {
	succeeded := r.Succeeded()
	if deployMode != "pull" || r.Image != "" {
		return succeeded
	}
	return slices.DeleteFunc(succeeded, func(d Deployment) bool { return !ValidImageTag(d.ImageTag) })
}
