package targets

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/validate"
)

// Input holds the settings of a target as a client sends them. Empty text and omitted fields keep
// the current value.
type Input struct {
	Name        string `json:"name"`
	NodeID      int64  `json:"node_id"`
	Branch      string `json:"branch"`
	WorkDir     string `json:"work_dir"`
	ComposeFile string `json:"compose_file"`
	ComposeName string `json:"compose_name"`
	MigrateMode string `json:"migrate_mode"`
	// Omitted keeps the current value; empty uses the panel's own.
	TunnelID *string `json:"tunnel_id"`
	ZoneID   *string `json:"zone_id"`
}

var (
	tunnelIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	zoneIDPattern   = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// newTarget returns the settings that a new target of a project starts from.
func newTarget(p *db.Project) db.Target {
	return db.Target{
		ProjectID:   p.ID,
		NodeID:      p.NodeID,
		Branch:      cmp.Or(p.GitBranch, "main"),
		WorkDir:     p.WorkDir,
		ComposeFile: p.ComposeFile,
		ComposeName: p.Slug,
		MigrateMode: db.MigrateOff,
	}
}

// place returns base with the name and server of in.
func place(in Input, base db.Target) (db.Target, error) {
	t := base
	t.Name = cmp.Or(strings.TrimSpace(in.Name), base.Name)
	if t.Name == "" {
		return t, apperr.Invalid("name is required")
	}
	if in.NodeID > 0 {
		t.NodeID = in.NodeID
	}
	if t.NodeID != base.NodeID {
		t.TunnelID = "" // it runs on the previous server
	}
	return t, nil
}

// configure returns base with the other settings of in.
func configure(in Input, base db.Target, baseDir string) (*db.Target, error) {
	t := base
	t.Branch = cmp.Or(strings.TrimSpace(in.Branch), base.Branch)
	if strings.HasPrefix(t.Branch, "-") || strings.ContainsAny(t.Branch, " \t\r\n") {
		return nil, apperr.Invalid("invalid branch name")
	}

	var err error
	if strings.TrimSpace(in.WorkDir) != "" {
		if t.WorkDir, err = validate.AllowedPath(baseDir, in.WorkDir); err != nil {
			return nil, apperr.Invalid("invalid work_dir: " + err.Error())
		}
	}
	if t.ComposeFile, err = validate.ComposeFile(cmp.Or(strings.TrimSpace(in.ComposeFile), base.ComposeFile)); err != nil {
		return nil, apperr.Invalid(err.Error())
	}
	t.ComposeName = cmp.Or(strings.TrimSpace(in.ComposeName), base.ComposeName)
	if !validate.Slug(t.ComposeName) {
		return nil, apperr.Invalid("compose_name must match ^[a-z0-9][a-z0-9-]{0,62}$")
	}

	t.MigrateMode = cmp.Or(strings.TrimSpace(in.MigrateMode), base.MigrateMode)
	switch t.MigrateMode {
	case db.MigrateOff, db.MigrateManual, db.MigrateAuto:
	default:
		return nil, apperr.Invalid("migrate_mode must be one of: off, manual, auto")
	}

	if in.TunnelID != nil {
		t.TunnelID = strings.ToLower(strings.TrimSpace(*in.TunnelID))
	}
	if t.TunnelID != "" && !tunnelIDPattern.MatchString(t.TunnelID) {
		return nil, apperr.Invalid("tunnel_id must be a UUID, such as 6ff42ae2-765d-4adf-8112-31c55c1551ef")
	}
	if in.ZoneID != nil {
		t.ZoneID = strings.ToLower(strings.TrimSpace(*in.ZoneID))
	}
	if t.ZoneID != "" && !zoneIDPattern.MatchString(t.ZoneID) {
		return nil, apperr.Invalid("zone_id must have 32 hexadecimal characters")
	}
	return &t, nil
}

// checkPrimary refuses changes to a primary target that belong in the settings of its project.
func checkPrimary(existing, changed db.Target) error {
	allowed := existing
	allowed.Name, allowed.MigrateMode = changed.Name, changed.MigrateMode
	allowed.TunnelID, allowed.ZoneID = changed.TunnelID, changed.ZoneID
	if changed != allowed {
		return apperr.Invalid("primary target follows the project settings; only its name, migrate_mode, tunnel_id, and zone_id can be changed here")
	}
	return nil
}
