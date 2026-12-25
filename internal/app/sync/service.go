package syncsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
)

// Service manages SyncTargets, outbox hooks, connection diagnostics, mirrors, and age-encrypted full snapshots.
type Service struct {
	txr                   *postgres.TxRunner
	blobs                 *blobstore.LocalStore
	keys                  *security.KeyRing
	syncAllowedCIDRs      []netip.Prefix
	allowedLocalSyncRoots []string
	schemaVersion         int64
}

// NewService constructs a SyncService.
func NewService(
	txr *postgres.TxRunner,
	blobs *blobstore.LocalStore,
	keys *security.KeyRing,
	syncAllowedCIDRStrings []string,
	allowedLocalSyncRoots []string,
	schemaVersion int64,
) (*Service, error) {
	cidrs, err := security.ParseCIDRList(syncAllowedCIDRStrings)
	if err != nil {
		return nil, fmt.Errorf("invalid BUDDE_SYNC_ALLOWED_CIDRS: %w", err)
	}
	return &Service{
		txr:                   txr,
		blobs:                 blobs,
		keys:                  keys,
		syncAllowedCIDRs:      cidrs,
		allowedLocalSyncRoots: allowedLocalSyncRoots,
		schemaVersion:         schemaVersion,
	}, nil
}

// CreateTarget validates, envelope-encrypts, and persists a SyncTarget.
func (s *Service) CreateTarget(ctx context.Context, req CreateSyncTargetRequest, actor workspace.Actor) (SyncTargetDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "sync target name must be 1..80 characters")
	}
	if req.DriverType != "local_fs" && req.DriverType != "s3_compatible" {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "driver_type must be local_fs or s3_compatible")
	}
	if req.Mode != "readable_mirror" && req.Mode != "full_snapshot" {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "mode must be readable_mirror or full_snapshot")
	}
	scopeMode := req.ScopeMode
	if scopeMode == "" {
		scopeMode = "all_spaces"
	}
	spaceIDs := req.SpaceIDs
	if spaceIDs == nil {
		spaceIDs = []string{}
	}
	if req.Mode == "full_snapshot" {
		scopeMode = "all_spaces"
		spaceIDs = []string{}
	}
	onTrash := req.OnSpaceTrash
	if onTrash == "" {
		onTrash = "delete_mirror"
	}
	linkMode := req.LinkRenderMode
	if linkMode == "" {
		linkMode = "raw_wikilink"
	}
	debounce := req.DebounceSec
	if debounce == 0 {
		debounce = 30
	}
	if debounce < 10 || debounce > 300 {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "debounce_sec must be 10..300")
	}
	cron := strings.TrimSpace(req.ReconcileCron)
	if cron == "" {
		cron = "0 3 * * *"
	}
	encPol := req.EncryptionPolicy
	if encPol.Mode == "" {
		encPol.Mode = "none"
	}
	if encPol.Mode != "none" && encPol.Mode != "age" {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "encryption_policy.mode must be none or age")
	}
	if encPol.Mode == "age" {
		if _, _, err := parseAgeRecipients(encPol.Recipients); err != nil {
			return SyncTargetDTO{}, err
		}
	}
	var drvCfg storage.DriverConfig
	if err := json.Unmarshal(req.DriverConfig, &drvCfg); err != nil {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "invalid driver_config JSON")
	}
	// Validate driver root/endpoint immediately (fail closed on SSRF or path escape).
	if drv, err := s.openDriver(req.DriverType, drvCfg); err != nil {
		return SyncTargetDTO{}, err
	} else {
		_ = drv.Close()
	}

	targetID := id.NewULID()
	cfgJSON, _ := json.Marshal(drvCfg)
	encCfg, err := s.keys.EncryptEnvelope("sync_targets", targetID, "driver_config_encrypted", cfgJSON)
	if err != nil {
		return SyncTargetDTO{}, err
	}
	retJSON, _ := json.Marshal(req.RetentionPolicy)
	encPolJSON, _ := json.Marshal(encPol)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	status := "idle"
	if !enabled {
		status = "paused"
	}

	var dto SyncTargetDTO
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			INSERT INTO sync_targets (
				id, name, driver_type, mode, scope_mode, space_ids, on_space_trash,
				link_render_mode, enabled, status, debounce_sec, reconcile_cron,
				retention_policy_json, encryption_policy_json, driver_config_encrypted
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
			RETURNING id, name, driver_type, mode, direction, scope_mode, space_ids, on_space_trash,
			          link_render_mode, enabled, status, needs_full_reconcile, debounce_sec, reconcile_cron,
			          retention_policy_json, encryption_policy_json, driver_config_encrypted, last_run_at, created_at, updated_at
		`, targetID, name, req.DriverType, req.Mode, scopeMode, spaceIDs, onTrash, linkMode,
			enabled, status, debounce, cron, retJSON, encPolJSON, encCfg)
		var scanErr error
		dto, scanErr = s.scanTargetDTO(row)
		if scanErr != nil {
			return scanErr
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, outcome, details_json)
			VALUES ($1, 'sync_target_created', $2, $3, 'allowed', $4)
		`, id.NewULID(), actor.Type, actor.ID, fmt.Sprintf(`{"target_id":%q,"driver_type":%q,"mode":%q}`, targetID, req.DriverType, req.Mode))
		return nil
	})
	return dto, err
}

// ListTargets returns all configured SyncTargets (secrets stripped).
func (s *Service) ListTargets(ctx context.Context) ([]SyncTargetDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, name, driver_type, mode, direction, scope_mode, space_ids, on_space_trash,
		       link_render_mode, enabled, status, needs_full_reconcile, debounce_sec, reconcile_cron,
		       retention_policy_json, encryption_policy_json, driver_config_encrypted, last_run_at, created_at, updated_at
		FROM sync_targets ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SyncTargetDTO, 0)
	for rows.Next() {
		dto, err := s.scanTargetDTO(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

// UpdateTarget updates target settings or encryption/driver config.
func (s *Service) UpdateTarget(ctx context.Context, targetID string, req CreateSyncTargetRequest) (SyncTargetDTO, error) {
	var dto SyncTargetDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var curDriver, curMode, curName, curScope, curTrash, curLink, curCron string
		var curSpaceIDs []string
		var curDebounce int
		var curEnabled bool
		var curRet, curEncPol, curEncCfg []byte
		if err := tx.QueryRow(ctx, `
			SELECT name, driver_type, mode, scope_mode, space_ids, on_space_trash, link_render_mode,
			       enabled, debounce_sec, reconcile_cron, retention_policy_json, encryption_policy_json, driver_config_encrypted
			FROM sync_targets WHERE id = $1 FOR UPDATE
		`, targetID).Scan(&curName, &curDriver, &curMode, &curScope, &curSpaceIDs, &curTrash, &curLink,
			&curEnabled, &curDebounce, &curCron, &curRet, &curEncPol, &curEncCfg); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "sync target not found")
			}
			return err
		}
		if strings.TrimSpace(req.Name) != "" {
			curName = strings.TrimSpace(req.Name)
		}
		if req.EncryptionPolicy.Mode != "" {
			if req.EncryptionPolicy.Mode == "age" {
				if _, _, err := parseAgeRecipients(req.EncryptionPolicy.Recipients); err != nil {
					return err
				}
			}
			curEncPol, _ = json.Marshal(req.EncryptionPolicy)
		}
		if len(req.DriverConfig) > 0 && string(req.DriverConfig) != "null" {
			var drvCfg storage.DriverConfig
			if err := json.Unmarshal(req.DriverConfig, &drvCfg); err != nil {
				return errs.New(errs.ErrValidationFailed, "invalid driver_config")
			}
			drv, err := s.openDriver(curDriver, drvCfg)
			if err != nil {
				return err
			}
			_ = drv.Close()
			cfgJSON, _ := json.Marshal(drvCfg)
			curEncCfg, err = s.keys.EncryptEnvelope("sync_targets", targetID, "driver_config_encrypted", cfgJSON)
			if err != nil {
				return err
			}
		}
		if req.DebounceSec >= 10 && req.DebounceSec <= 300 {
			curDebounce = req.DebounceSec
		}
		if req.Enabled != nil {
			curEnabled = *req.Enabled
		}
		row := tx.QueryRow(ctx, `
			UPDATE sync_targets
			SET name=$2, debounce_sec=$3, enabled=$4, encryption_policy_json=$5, driver_config_encrypted=$6, updated_at=NOW()
			WHERE id = $1
			RETURNING id, name, driver_type, mode, direction, scope_mode, space_ids, on_space_trash,
			          link_render_mode, enabled, status, needs_full_reconcile, debounce_sec, reconcile_cron,
			          retention_policy_json, encryption_policy_json, driver_config_encrypted, last_run_at, created_at, updated_at
		`, targetID, curName, curDebounce, curEnabled, curEncPol, curEncCfg)
		var scanErr error
		dto, scanErr = s.scanTargetDTO(row)
		return scanErr
	})
	return dto, err
}

// DeleteTarget removes a sync target configuration (never deletes remote files).
func (s *Service) DeleteTarget(ctx context.Context, targetID string) error {
	tag, err := s.txr.Pool().Exec(ctx, `DELETE FROM sync_targets WHERE id = $1`, targetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errs.New(errs.ErrNotFound, "sync target not found")
	}
	return nil
}

// PauseTarget pauses a sync target.
func (s *Service) PauseTarget(ctx context.Context, targetID string) (SyncTargetDTO, error) {
	row := s.txr.Pool().QueryRow(ctx, `
		UPDATE sync_targets SET enabled = FALSE, status = 'paused', updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, driver_type, mode, direction, scope_mode, space_ids, on_space_trash,
		          link_render_mode, enabled, status, needs_full_reconcile, debounce_sec, reconcile_cron,
		          retention_policy_json, encryption_policy_json, driver_config_encrypted, last_run_at, created_at, updated_at
	`, targetID)
	return s.scanTargetDTO(row)
}

// ResumeTarget resumes a paused/error sync target.
func (s *Service) ResumeTarget(ctx context.Context, targetID string) (SyncTargetDTO, error) {
	row := s.txr.Pool().QueryRow(ctx, `
		UPDATE sync_targets SET enabled = TRUE, status = 'idle', updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, driver_type, mode, direction, scope_mode, space_ids, on_space_trash,
		          link_render_mode, enabled, status, needs_full_reconcile, debounce_sec, reconcile_cron,
		          retention_policy_json, encryption_policy_json, driver_config_encrypted, last_run_at, created_at, updated_at
	`, targetID)
	return s.scanTargetDTO(row)
}

// TestConnection executes the 4-step diagnostic probe on targetID.
func (s *Service) TestConnection(ctx context.Context, targetID string) (storage.ConnectionDiagnostic, error) {
	drv, _, err := s.loadTargetDriver(ctx, targetID)
	if err != nil {
		return storage.ConnectionDiagnostic{
			OK: false,
			Steps: []storage.DiagnosticStep{
				{Step: "reachability", OK: false, Message: err.Error()},
			},
		}, nil
	}
	defer drv.Close()
	return drv.TestConnection(ctx), nil
}

// ListRuns returns recent sync runs for targetID.
func (s *Service) ListRuns(ctx context.Context, targetID string) ([]SyncRunDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, target_id, trigger, status, started_at, finished_at, duration_ms,
		       added_count, updated_count, deleted_count, skipped_count, error_count,
		       bytes_transferred, gc_lock_active, error_summary
		FROM sync_runs WHERE target_id = $1 ORDER BY started_at DESC LIMIT 30
	`, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SyncRunDTO, 0)
	for rows.Next() {
		var r SyncRunDTO
		if err := rows.Scan(&r.ID, &r.TargetID, &r.Trigger, &r.Status, &r.StartedAt, &r.FinishedAt,
			&r.DurationMS, &r.AddedCount, &r.UpdatedCount, &r.DeletedCount, &r.SkippedCount,
			&r.ErrorCount, &r.BytesTransferred, &r.GCLockActive, &r.ErrorSummary); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListErrors returns sanitized sync errors for targetID.
func (s *Service) ListErrors(ctx context.Context, targetID string) ([]SyncErrorLogDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, run_id, target_id, entity_type, entity_id, remote_key, error_code,
		       http_status, message_sanitized, retry_count, created_at
		FROM sync_error_logs WHERE target_id = $1 ORDER BY created_at DESC LIMIT 50
	`, targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SyncErrorLogDTO, 0)
	for rows.Next() {
		var e SyncErrorLogDTO
		if err := rows.Scan(&e.ID, &e.RunID, &e.TargetID, &e.EntityType, &e.EntityID, &e.RemoteKey,
			&e.ErrorCode, &e.HTTPStatus, &e.MessageSanitized, &e.RetryCount, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetHealthSummary computes overall sync health for the 26px bottom status bar.
func (s *Service) GetHealthSummary(ctx context.Context) (HealthSummary, error) {
	var sum HealthSummary
	sum.OverallState = "none"
	rows, err := s.txr.Pool().Query(ctx, `SELECT enabled, status, last_run_at FROM sync_targets`)
	if err != nil {
		return sum, err
	}
	defer rows.Close()
	hasRunning, hasDegraded, hasAuthErr, hasEnabled := false, false, false, false
	for rows.Next() {
		var enabled bool
		var st string
		var last *time.Time
		if err := rows.Scan(&enabled, &st, &last); err != nil {
			return sum, err
		}
		sum.TargetCount++
		if enabled {
			sum.EnabledCount++
			hasEnabled = true
		}
		if last != nil && (sum.LastSyncAt == nil || last.After(*sum.LastSyncAt)) {
			cp := *last
			sum.LastSyncAt = &cp
		}
		switch st {
		case "auth_error":
			hasAuthErr = true
			sum.ErrorCount++
		case "degraded":
			hasDegraded = true
			sum.ErrorCount++
		case "running":
			hasRunning = true
		}
	}
	switch {
	case sum.TargetCount == 0:
		sum.OverallState = "none"
	case hasAuthErr:
		sum.OverallState = "auth_error"
	case hasDegraded:
		sum.OverallState = "degraded"
	case hasRunning:
		sum.OverallState = "running"
	case !hasEnabled:
		sum.OverallState = "paused"
	default:
		sum.OverallState = "ok"
	}
	return sum, rows.Err()
}

// EmitOutboxTx appends a change event inside workspace mutation transactions.
func (s *Service) EmitOutboxTx(ctx context.Context, tx pgx.Tx, spaceID string, srcSpaceID *string, entityType, entityID, eventType string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO sync_outbox_events (space_id, source_space_id, entity_type, entity_id, event_type)
		VALUES ($1, $2, $3, $4, $5)
	`, spaceID, srcSpaceID, entityType, entityID, eventType)
	return err
}

func (s *Service) openDriver(driverType string, cfg storage.DriverConfig) (storage.SyncTargetDriver, error) {
	switch driverType {
	case "local_fs":
		return storage.NewLocalFSDriver(cfg.RootPath, s.allowedLocalSyncRoots)
	case "s3_compatible":
		return storage.NewS3Driver(cfg, s.syncAllowedCIDRs)
	default:
		return nil, errs.New(errs.ErrValidationFailed, "unsupported driver_type")
	}
}

type targetInternal struct {
	ID            string
	DriverType    string
	Mode          string
	ScopeMode     string
	SpaceIDs      []string
	OnSpaceTrash  string
	LinkRender    string
	Retention     RetentionPolicy
	EncPolicy     EncryptionPolicy
	DriverCfg     storage.DriverConfig
}

func (s *Service) loadTargetDriver(ctx context.Context, targetID string) (storage.SyncTargetDriver, targetInternal, error) {
	var ti targetInternal
	var retRaw, encPolRaw, encCfg []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, driver_type, mode, scope_mode, space_ids, on_space_trash, link_render_mode,
		       retention_policy_json, encryption_policy_json, driver_config_encrypted
		FROM sync_targets WHERE id = $1
	`, targetID).Scan(&ti.ID, &ti.DriverType, &ti.Mode, &ti.ScopeMode, &ti.SpaceIDs, &ti.OnSpaceTrash,
		&ti.LinkRender, &retRaw, &encPolRaw, &encCfg)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ti, errs.New(errs.ErrNotFound, "sync target not found")
	}
	if err != nil {
		return nil, ti, err
	}
	plain, err := s.keys.DecryptEnvelope("sync_targets", ti.ID, "driver_config_encrypted", encCfg)
	if err != nil {
		return nil, ti, err
	}
	if err := json.Unmarshal(plain, &ti.DriverCfg); err != nil {
		return nil, ti, err
	}
	_ = json.Unmarshal(retRaw, &ti.Retention)
	_ = json.Unmarshal(encPolRaw, &ti.EncPolicy)
	if ti.EncPolicy.Mode == "" {
		ti.EncPolicy.Mode = "none"
	}
	drv, err := s.openDriver(ti.DriverType, ti.DriverCfg)
	return drv, ti, err
}

func (s *Service) scanTargetDTO(row interface{ Scan(...any) error }) (SyncTargetDTO, error) {
	var dto SyncTargetDTO
	var retRaw, encPolRaw, encCfg []byte
	err := row.Scan(&dto.ID, &dto.Name, &dto.DriverType, &dto.Mode, &dto.Direction, &dto.ScopeMode,
		&dto.SpaceIDs, &dto.OnSpaceTrash, &dto.LinkRenderMode, &dto.Enabled, &dto.Status,
		&dto.NeedsFullReconcile, &dto.DebounceSec, &dto.ReconcileCron, &retRaw, &encPolRaw,
		&encCfg, &dto.LastRunAt, &dto.CreatedAt, &dto.UpdatedAt)
	if err != nil {
		return dto, err
	}
	if dto.SpaceIDs == nil {
		dto.SpaceIDs = []string{}
	}
	_ = json.Unmarshal(retRaw, &dto.RetentionPolicy)
	_ = json.Unmarshal(encPolRaw, &dto.EncryptionPolicy)
	if dto.EncryptionPolicy.Mode == "" {
		dto.EncryptionPolicy.Mode = "none"
	}
	if plain, dErr := s.keys.DecryptEnvelope("sync_targets", dto.ID, "driver_config_encrypted", encCfg); dErr == nil {
		var cfg storage.DriverConfig
		if json.Unmarshal(plain, &cfg) == nil {
			if dto.DriverType == "local_fs" {
				dto.EndpointSummary = cfg.RootPath
			} else {
				dto.EndpointSummary = fmt.Sprintf("%s/%s", strings.TrimRight(cfg.Endpoint, "/"), cfg.Bucket)
			}
		}
	}
	return dto, nil
}

func parseAgeRecipients(raw []string) ([]age.Recipient, string, error) {
	if len(raw) == 0 {
		return nil, "", errs.New(errs.ErrValidationFailed, "encryption_policy.recipients is required for age mode")
	}
	cleaned := make([]string, 0, len(raw))
	recipients := make([]age.Recipient, 0, len(raw))
	for _, r := range raw {
		tr := strings.TrimSpace(r)
		if tr == "" {
			continue
		}
		if strings.HasPrefix(tr, "AGE-SECRET-KEY-") {
			return nil, "", errs.New(errs.ErrValidationFailed, "age private keys MUST NEVER be stored on the server")
		}
		parsed, err := age.ParseX25519Recipient(tr)
		if err != nil {
			return nil, "", errs.New(errs.ErrValidationFailed, "invalid age1 public key recipient")
		}
		cleaned = append(cleaned, tr)
		recipients = append(recipients, parsed)
	}
	if len(recipients) == 0 {
		return nil, "", errs.New(errs.ErrValidationFailed, "at least one valid age1 public key is required")
	}
	sort.Strings(cleaned)
	sum := sha256.Sum256([]byte(strings.Join(cleaned, "\n")))
	return recipients, hex.EncodeToString(sum[:])[:12], nil
}
