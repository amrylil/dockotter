package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// DomainProviderRecord stores encrypted provider credentials and settings in SQLite.
type DomainProviderRecord struct {
	Provider      string
	Enabled       bool
	ConfigJSONEnc string
	UpdatedAt     time.Time
}

// Domain represents a managed domain binding for either the Panel or a Project.
type Domain struct {
	ID               int64
	ProjectID        *int64
	ProjectName      string
	TargetID         int64 // 0 is served by the panel's own tunnel or proxy
	TargetName       string
	Hostname         string
	Provider         string
	TargetURL        string
	TLSMode          string
	WebSocketEnabled bool
	SSEEnabled       bool
	Status           string
	LastError        string
	ProviderRecordID string
	// AppliedTunnelID and AppliedZoneID tell where a Cloudflare domain was last set up. They are empty
	// before the first sync, and on domains set up before targets had tunnels.
	AppliedTunnelID string
	AppliedZoneID   string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const domainSelectColumns = `
	d.id, d.project_id, COALESCE(p.name, ''), d.hostname, d.provider, d.target_url,
	d.tls_mode, d.websocket_enabled, d.sse_enabled, d.status,
	COALESCE(d.last_error, ''), COALESCE(d.provider_record_id, ''),
	COALESCE(d.target_id, 0), COALESCE((SELECT name FROM targets WHERE targets.id = d.target_id), ''),
	d.applied_tunnel_id, d.applied_zone_id,
	d.created_at, d.updated_at
`

func scanDomainProvider(scanner rowScanner) (*DomainProviderRecord, error) {
	var rec DomainProviderRecord
	var enabledInt int
	var updatedRaw string
	if err := scanner.Scan(&rec.Provider, &enabledInt, &rec.ConfigJSONEnc, &updatedRaw); err != nil {
		return nil, err
	}
	rec.Enabled = enabledInt != 0
	rec.UpdatedAt = parseSQLiteTime(updatedRaw)
	return &rec, nil
}

func scanDomain(scanner rowScanner) (*Domain, error) {
	var d Domain
	var projectID sql.NullInt64
	var wsInt, sseInt int
	var createdRaw, updatedRaw string
	if err := scanner.Scan(
		&d.ID,
		&projectID,
		&d.ProjectName,
		&d.Hostname,
		&d.Provider,
		&d.TargetURL,
		&d.TLSMode,
		&wsInt,
		&sseInt,
		&d.Status,
		&d.LastError,
		&d.ProviderRecordID,
		&d.TargetID,
		&d.TargetName,
		&d.AppliedTunnelID,
		&d.AppliedZoneID,
		&createdRaw,
		&updatedRaw,
	); err != nil {
		return nil, err
	}
	if projectID.Valid {
		id := projectID.Int64
		d.ProjectID = &id
	}
	d.WebSocketEnabled = wsInt != 0
	d.SSEEnabled = sseInt != 0
	d.CreatedAt = parseSQLiteTime(createdRaw)
	d.UpdatedAt = parseSQLiteTime(updatedRaw)
	return &d, nil
}

// GetDomainProvider fetches the stored provider record or ErrNotFound if not yet configured.
func GetDomainProvider(ctx context.Context, database *sql.DB, provider string) (*DomainProviderRecord, error) {
	rec, err := scanDomainProvider(database.QueryRowContext(ctx, `
		SELECT provider, enabled, config_json_enc, updated_at
		FROM domain_providers
		WHERE provider = ?
	`, provider))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get domain provider: %w", err)
	}
	return rec, nil
}

// ListDomainProviders returns all saved provider configurations.
func ListDomainProviders(ctx context.Context, database *sql.DB) ([]*DomainProviderRecord, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT provider, enabled, config_json_enc, updated_at
		FROM domain_providers
		ORDER BY provider ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list domain providers: %w", err)
	}
	defer rows.Close()

	var out []*DomainProviderRecord
	for rows.Next() {
		rec, err := scanDomainProvider(rows)
		if err != nil {
			return nil, fmt.Errorf("scan domain provider: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate domain providers: %w", err)
	}
	return out, nil
}

// UpsertDomainProvider creates or updates encrypted settings for provider.
func UpsertDomainProvider(ctx context.Context, database *sql.DB, provider string, enabled bool, configJSONEnc string) error {
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO domain_providers (provider, enabled, config_json_enc, updated_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(provider) DO UPDATE SET
			enabled = excluded.enabled,
			config_json_enc = excluded.config_json_enc,
			updated_at = CURRENT_TIMESTAMP
	`, provider, enabledInt, configJSONEnc); err != nil {
		return fmt.Errorf("upsert domain provider: %w", err)
	}
	return nil
}

// ListDomains returns managed domains, optionally filtered by projectID.
func ListDomains(ctx context.Context, database *sql.DB, projectID *int64) ([]*Domain, error) {
	query := `
		SELECT ` + domainSelectColumns + `
		FROM domains d
		LEFT JOIN projects p ON p.id = d.project_id
	`
	var args []any
	if projectID != nil {
		query += ` WHERE d.project_id = ? `
		args = append(args, *projectID)
	}
	query += ` ORDER BY d.id DESC `

	rows, err := database.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list domains: %w", err)
	}
	defer rows.Close()

	var out []*Domain
	for rows.Next() {
		d, err := scanDomain(rows)
		if err != nil {
			return nil, fmt.Errorf("scan domain: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate domains: %w", err)
	}
	return out, nil
}

// GetDomainByID returns a single domain binding by primary key.
func GetDomainByID(ctx context.Context, database *sql.DB, id int64) (*Domain, error) {
	d, err := scanDomain(database.QueryRowContext(ctx, `
		SELECT `+domainSelectColumns+`
		FROM domains d
		LEFT JOIN projects p ON p.id = d.project_id
		WHERE d.id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get domain by id: %w", err)
	}
	return d, nil
}

// CreateDomain inserts a new managed domain binding in pending status.
func CreateDomain(ctx context.Context, database *sql.DB, d *Domain) (*Domain, error) {
	var projParam any
	if d.ProjectID != nil && *d.ProjectID > 0 {
		projParam = *d.ProjectID
	}
	wsInt := 0
	if d.WebSocketEnabled {
		wsInt = 1
	}
	sseInt := 0
	if d.SSEEnabled {
		sseInt = 1
	}
	tlsMode := d.TLSMode
	if tlsMode == "" {
		tlsMode = "auto"
	}

	res, err := database.ExecContext(ctx, `
		INSERT INTO domains (
			project_id, hostname, provider, target_url, tls_mode,
			websocket_enabled, sse_enabled, target_id, status
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0), 'pending')
	`, projParam, d.Hostname, d.Provider, d.TargetURL, tlsMode, wsInt, sseInt, d.TargetID)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create domain: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read created domain id: %w", err)
	}
	return GetDomainByID(ctx, database, id)
}

// UpdateDomain updates editable domain fields and resets sync state to pending.
func UpdateDomain(ctx context.Context, database *sql.DB, d *Domain) (*Domain, error) {
	var projParam any
	if d.ProjectID != nil && *d.ProjectID > 0 {
		projParam = *d.ProjectID
	}
	wsInt := 0
	if d.WebSocketEnabled {
		wsInt = 1
	}
	sseInt := 0
	if d.SSEEnabled {
		sseInt = 1
	}

	res, err := database.ExecContext(ctx, `
		UPDATE domains
		SET project_id = ?,
			hostname = ?,
			provider = ?,
			target_url = ?,
			tls_mode = ?,
			websocket_enabled = ?,
			sse_enabled = ?,
			target_id = NULLIF(?, 0),
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, projParam, d.Hostname, d.Provider, d.TargetURL, d.TLSMode, wsInt, sseInt, d.TargetID, d.ID)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("update domain: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("update domain rows affected: %w", err)
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	return GetDomainByID(ctx, database, d.ID)
}

// SaveDomainSyncState records the result of the latest synchronization of d with its provider.
func SaveDomainSyncState(ctx context.Context, database *sql.DB, d *Domain) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE domains
		SET status = ?,
			last_error = ?,
			provider_record_id = ?,
			applied_tunnel_id = ?,
			applied_zone_id = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, d.Status, d.LastError, d.ProviderRecordID, d.AppliedTunnelID, d.AppliedZoneID, d.ID); err != nil {
		return fmt.Errorf("save domain sync state: %w", err)
	}
	return nil
}

// DeleteDomain deletes a domain row by ID.
func DeleteDomain(ctx context.Context, database *sql.DB, id int64) error {
	res, err := database.ExecContext(ctx, `DELETE FROM domains WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete domain: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete domain rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
