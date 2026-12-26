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

func validatePolicySchedule(mode, preset string) (string, error) {
	p := strings.TrimSpace(preset)
	if p == "" {
		return "manual", nil
	}
	switch p {
	case "manual", "on_change", "cron", "every_6h", "daily_03", "weekly_sun_03":
		return p, nil
	default:
		return "", errs.New(errs.ErrValidationFailed, "invalid schedule_preset for "+mode)
	}
}

func validateOnSpaceTrash(v string) (string, error) {
	if v == "" {
		return "delete_mirror", nil
	}
	if v != "delete_mirror" && v != "archive_mirror" {
		return "", errs.New(errs.ErrValidationFailed, "on_space_trash must be delete_mirror or archive_mirror")
	}
	return v, nil
}

func validateLinkRenderMode(v string) (string, error) {
	if v == "" {
		return "raw_wikilink", nil
	}
	if v != "raw_wikilink" && v != "relative_markdown_readonly" {
		return "", errs.New(errs.ErrValidationFailed, "link_render_mode must be raw_wikilink or relative_markdown_readonly")
	}
	return v, nil
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ca := append([]string(nil), a...)
	cb := append([]string(nil), b...)
	sort.Strings(ca)
	sort.Strings(cb)
	for i := range ca {
		if ca[i] != cb[i] {
			return false
		}
	}
	return true
}

const selectTargetCols = `
	st.id, st.endpoint_id, COALESCE(se.name, ''), st.sub_path, st.name, st.driver_type, st.mode,
	st.direction, st.scope_mode, st.space_ids, st.on_space_trash, st.link_render_mode,
	st.enabled, st.status, st.needs_full_reconcile, st.debounce_sec, st.reconcile_cron,
	st.schedule_preset, st.retention_keep_last, st.retention_policy_json,
	st.encryption_policy_json, st.driver_config_encrypted, se.driver_config_encrypted,
	st.last_run_at, st.created_at, st.updated_at
`

// CreateTarget validates, envelope-encrypts, and persists a SyncTarget (policy).
// When endpoint_id is provided, it attaches to the existing Layer-1 storage endpoint with sub_path.
// When endpoint_id is omitted, it creates a backing storage_endpoints row transparently for compatibility.
func (s *Service) CreateTarget(ctx context.Context, req CreateSyncTargetRequest, actor workspace.Actor) (SyncTargetDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "sync target name must be 1..80 characters")
	}
	if req.Mode != "readable_mirror" && req.Mode != "full_snapshot" {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "mode must be readable_mirror or full_snapshot")
	}
	subPath, err := CleanSubPath(req.SubPath)
	if err != nil {
		return SyncTargetDTO{}, err
	}
	schedPreset, err := validatePolicySchedule(req.Mode, req.SchedulePreset)
	if err != nil {
		return SyncTargetDTO{}, err
	}
	scopeMode := req.ScopeMode
	if scopeMode == "" {
		scopeMode = "all_spaces"
	}
	if scopeMode != "all_spaces" && scopeMode != "selected_spaces" {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "scope_mode must be all_spaces or selected_spaces")
	}
	spaceIDs := req.SpaceIDs
	if spaceIDs == nil {
		spaceIDs = []string{}
	}
	if req.Mode == "full_snapshot" {
		scopeMode = "all_spaces"
		spaceIDs = []string{}
	} else if scopeMode == "selected_spaces" && len(spaceIDs) == 0 {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "at least one space must be selected for selected_spaces scope")
	}
	onTrash, err := validateOnSpaceTrash(req.OnSpaceTrash)
	if err != nil {
		return SyncTargetDTO{}, err
	}
	linkMode, err := validateLinkRenderMode(req.LinkRenderMode)
	if err != nil {
		return SyncTargetDTO{}, err
	}
	debounce := req.DebounceSec
	if debounce == 0 {
		if req.Mode == "full_snapshot" {
			debounce = 180
		} else {
			debounce = 30
		}
	}
	if debounce < 10 || debounce > 3600 {
		return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "debounce_sec must be 10..3600")
	}
	cron := strings.TrimSpace(req.ReconcileCron)
	if schedPreset == "cron" {
		if cron == "" {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "reconcile_cron is required when schedule_preset is cron")
		}
		if _, cErr := ParseCron(cron); cErr != nil {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "invalid cron expression: "+cErr.Error())
		}
	} else if cron != "" {
		if _, cErr := ParseCron(cron); cErr != nil {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "invalid cron expression: "+cErr.Error())
		}
	}
	retKeepLast := 0
	if req.Mode == "full_snapshot" && req.RetentionKeepLast != nil {
		retKeepLast = *req.RetentionKeepLast
		if retKeepLast < 0 || retKeepLast > 365 {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "retention_keep_last must be 0..365")
		}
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

	endpointID := strings.TrimSpace(req.EndpointID)
	driverType := req.DriverType
	var epEncCfg []byte
	var createInlineEP bool

	if endpointID != "" {
		var baseCfg storage.DriverConfig
		driverType, baseCfg, _, err = s.loadEndpointConfig(ctx, endpointID)
		if err != nil {
			return SyncTargetDTO{}, err
		}
		composed := ComposeDriverConfig(driverType, baseCfg, subPath)
		drv, oErr := s.openDriver(driverType, composed)
		if oErr != nil {
			return SyncTargetDTO{}, oErr
		}
		_ = drv.Close()
	} else {
		if driverType != "local_fs" && driverType != "s3_compatible" {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "driver_type must be local_fs or s3_compatible")
		}
		var drvCfg storage.DriverConfig
		if err := json.Unmarshal(req.DriverConfig, &drvCfg); err != nil {
			return SyncTargetDTO{}, errs.New(errs.ErrValidationFailed, "invalid driver_config JSON")
		}
		composed := ComposeDriverConfig(driverType, drvCfg, subPath)
		if drv, err := s.openDriver(driverType, composed); err != nil {
			return SyncTargetDTO{}, err
		} else {
			_ = drv.Close()
		}
		endpointID = id.NewULID()
		cfgJSON, _ := json.Marshal(drvCfg)
		epEncCfg, err = s.keys.EncryptEnvelope("storage_endpoints", endpointID, "driver_config_encrypted", cfgJSON)
		if err != nil {
			return SyncTargetDTO{}, err
		}
		createInlineEP = true
	}

	targetID := id.NewULID()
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
		if createInlineEP {
			if _, err := tx.Exec(ctx, `
				INSERT INTO storage_endpoints (id, name, driver_type, driver_config_encrypted)
				VALUES ($1, $2, $3, $4)
			`, endpointID, name, driverType, epEncCfg); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_targets (
				id, endpoint_id, sub_path, name, driver_type, mode, scope_mode, space_ids, on_space_trash,
				link_render_mode, enabled, status, debounce_sec, reconcile_cron, schedule_preset,
				retention_keep_last, retention_policy_json, encryption_policy_json, driver_config_encrypted
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,'\x'::bytea)
		`, targetID, endpointID, subPath, name, driverType, req.Mode, scopeMode, spaceIDs, onTrash, linkMode,
			enabled, status, debounce, cron, schedPreset, retKeepLast, retJSON, encPolJSON); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			SELECT `+selectTargetCols+`
			FROM sync_targets st
			LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
			WHERE st.id = $1
		`, targetID)
		var scanErr error
		dto, scanErr = s.scanTargetDTO(row)
		if scanErr != nil {
			return scanErr
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, outcome, details_json)
			VALUES ($1, 'sync_target_created', $2, $3, 'allowed', $4)
		`, id.NewULID(), actor.Type, actor.ID, fmt.Sprintf(`{"target_id":%q,"endpoint_id":%q,"driver_type":%q,"mode":%q}`, targetID, endpointID, driverType, req.Mode))
		return nil
	})
	return dto, err
}

// ListTargets returns all configured SyncTargets (secrets stripped).
func (s *Service) ListTargets(ctx context.Context) ([]SyncTargetDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT `+selectTargetCols+`
		FROM sync_targets st
		LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
		ORDER BY st.created_at ASC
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

// UpdateTarget updates policy settings, endpoint binding, sub-path, scope, schedule, retention, or encryption.
func (s *Service) UpdateTarget(ctx context.Context, targetID string, req CreateSyncTargetRequest) (SyncTargetDTO, error) {
	var dto SyncTargetDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var curEndpointID *string
		var curSubPath, curDriver, curMode, curName, curScope, curTrash, curLink, curCron, curSched string
		var curSpaceIDs []string
		var curDebounce, curRetKeep int
		var curEnabled, curNeedsReconcile bool
		var curRet, curEncPol, curEncCfg []byte
		if err := tx.QueryRow(ctx, `
			SELECT endpoint_id, sub_path, name, driver_type, mode, scope_mode, space_ids, on_space_trash,
			       link_render_mode, enabled, needs_full_reconcile, debounce_sec, reconcile_cron,
			       schedule_preset, retention_keep_last, retention_policy_json, encryption_policy_json,
			       driver_config_encrypted
			FROM sync_targets WHERE id = $1 FOR UPDATE
		`, targetID).Scan(&curEndpointID, &curSubPath, &curName, &curDriver, &curMode, &curScope, &curSpaceIDs,
			&curTrash, &curLink, &curEnabled, &curNeedsReconcile, &curDebounce, &curCron,
			&curSched, &curRetKeep, &curRet, &curEncPol, &curEncCfg); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "sync target not found")
			}
			return err
		}

		nextName := curName
		if trimmed := strings.TrimSpace(req.Name); trimmed != "" {
			if len([]rune(trimmed)) > 80 {
				return errs.New(errs.ErrValidationFailed, "sync target name must be 1..80 characters")
			}
			nextName = trimmed
		}

		nextEndpointID := curEndpointID
		nextDriver := curDriver
		nextSubPath := curSubPath
		reconcileNeeded := curNeedsReconcile

		if req.SubPath != "" || (strings.TrimSpace(req.EndpointID) != "" && req.SubPath == "") {
			cleaned, cErr := CleanSubPath(req.SubPath)
			if cErr != nil {
				return cErr
			}
			if cleaned != curSubPath {
				nextSubPath = cleaned
				reconcileNeeded = true
			}
		}

		epChanged := false
		if trimmedEP := strings.TrimSpace(req.EndpointID); trimmedEP != "" {
			if curEndpointID == nil || *curEndpointID != trimmedEP {
				nextEndpointID = &trimmedEP
				epChanged = true
				reconcileNeeded = true
			}
		}

		if epChanged || nextSubPath != curSubPath {
			if nextEndpointID != nil {
				var epDriver string
				var epEnc []byte
				if err := tx.QueryRow(ctx, `
					SELECT driver_type, driver_config_encrypted FROM storage_endpoints WHERE id = $1
				`, *nextEndpointID).Scan(&epDriver, &epEnc); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return errs.New(errs.ErrNotFound, "storage endpoint not found")
					}
					return err
				}
				plain, dErr := s.keys.DecryptEnvelope("storage_endpoints", *nextEndpointID, "driver_config_encrypted", epEnc)
				if dErr != nil {
					return dErr
				}
				var baseCfg storage.DriverConfig
				if err := json.Unmarshal(plain, &baseCfg); err != nil {
					return err
				}
				composed := ComposeDriverConfig(epDriver, baseCfg, nextSubPath)
				drv, oErr := s.openDriver(epDriver, composed)
				if oErr != nil {
					return oErr
				}
				_ = drv.Close()
				nextDriver = epDriver
			}
		}

		nextScope := curScope
		nextSpaceIDs := curSpaceIDs
		if nextSpaceIDs == nil {
			nextSpaceIDs = []string{}
		}
		if req.ScopeMode != "" && curMode == "readable_mirror" {
			if req.ScopeMode != "all_spaces" && req.ScopeMode != "selected_spaces" {
				return errs.New(errs.ErrValidationFailed, "scope_mode must be all_spaces or selected_spaces")
			}
			if req.ScopeMode != curScope {
				reconcileNeeded = true
			}
			nextScope = req.ScopeMode
			if req.ScopeMode == "all_spaces" {
				if len(curSpaceIDs) > 0 {
					reconcileNeeded = true
				}
				nextSpaceIDs = []string{}
			} else {
				if req.SpaceIDs != nil {
					if !equalStringSlices(curSpaceIDs, req.SpaceIDs) {
						reconcileNeeded = true
					}
					nextSpaceIDs = req.SpaceIDs
				}
				if len(nextSpaceIDs) == 0 {
					return errs.New(errs.ErrValidationFailed, "at least one space must be selected for selected_spaces scope")
				}
			}
		}

		nextSched := curSched
		if strings.TrimSpace(req.SchedulePreset) != "" {
			v, err := validatePolicySchedule(curMode, req.SchedulePreset)
			if err != nil {
				return err
			}
			nextSched = v
		}

		nextCron := curCron
		if strings.TrimSpace(req.ReconcileCron) != "" {
			trimmedCron := strings.TrimSpace(req.ReconcileCron)
			if _, cErr := ParseCron(trimmedCron); cErr != nil {
				return errs.New(errs.ErrValidationFailed, "invalid cron expression: "+cErr.Error())
			}
			nextCron = trimmedCron
		} else if nextSched == "cron" && strings.TrimSpace(nextCron) == "" {
			return errs.New(errs.ErrValidationFailed, "reconcile_cron is required when schedule_preset is cron")
		} else if nextSched == "cron" {
			if _, cErr := ParseCron(nextCron); cErr != nil {
				return errs.New(errs.ErrValidationFailed, "invalid cron expression: "+cErr.Error())
			}
		}

		nextTrash := curTrash
		if req.OnSpaceTrash != "" {
			v, err := validateOnSpaceTrash(req.OnSpaceTrash)
			if err != nil {
				return err
			}
			nextTrash = v
		}

		nextLink := curLink
		if req.LinkRenderMode != "" {
			v, err := validateLinkRenderMode(req.LinkRenderMode)
			if err != nil {
				return err
			}
			nextLink = v
		}

		nextRetKeep := curRetKeep
		if curMode == "full_snapshot" && req.RetentionKeepLast != nil {
			if *req.RetentionKeepLast < 0 || *req.RetentionKeepLast > 365 {
				return errs.New(errs.ErrValidationFailed, "retention_keep_last must be 0..365")
			}
			nextRetKeep = *req.RetentionKeepLast
		}

		if req.EncryptionPolicy.Mode != "" {
			if req.EncryptionPolicy.Mode != "none" && req.EncryptionPolicy.Mode != "age" {
				return errs.New(errs.ErrValidationFailed, "encryption_policy.mode must be none or age")
			}
			if req.EncryptionPolicy.Mode == "age" {
				if _, _, err := parseAgeRecipients(req.EncryptionPolicy.Recipients); err != nil {
					return err
				}
			}
			curEncPol, _ = json.Marshal(req.EncryptionPolicy)
		}
		if len(req.DriverConfig) > 0 && string(req.DriverConfig) != "null" && nextEndpointID == nil {
			var drvCfg storage.DriverConfig
			if err := json.Unmarshal(req.DriverConfig, &drvCfg); err != nil {
				return errs.New(errs.ErrValidationFailed, "invalid driver_config")
			}
			drv, err := s.openDriver(nextDriver, drvCfg)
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
		if req.DebounceSec >= 10 && req.DebounceSec <= 3600 {
			curDebounce = req.DebounceSec
		}
		if req.Enabled != nil {
			curEnabled = *req.Enabled
		}

		if _, err := tx.Exec(ctx, `
			UPDATE sync_targets
			SET endpoint_id=$2, sub_path=$3, name=$4, driver_type=$5, scope_mode=$6, space_ids=$7,
			    on_space_trash=$8, link_render_mode=$9, debounce_sec=$10, reconcile_cron=$11,
			    schedule_preset=$12, retention_keep_last=$13, enabled=$14, needs_full_reconcile=$15,
			    encryption_policy_json=$16, driver_config_encrypted=$17, updated_at=NOW()
			WHERE id = $1
		`, targetID, nextEndpointID, nextSubPath, nextName, nextDriver, nextScope, nextSpaceIDs,
			nextTrash, nextLink, curDebounce, nextCron, nextSched, nextRetKeep, curEnabled, reconcileNeeded,
			curEncPol, curEncCfg); err != nil {
			return err
		}

		row := tx.QueryRow(ctx, `
			SELECT `+selectTargetCols+`
			FROM sync_targets st
			LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
			WHERE st.id = $1
		`, targetID)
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
	if _, err := s.txr.Pool().Exec(ctx, `
		UPDATE sync_targets SET enabled = FALSE, status = 'paused', updated_at = NOW() WHERE id = $1
	`, targetID); err != nil {
		return SyncTargetDTO{}, err
	}
	row := s.txr.Pool().QueryRow(ctx, `
		SELECT `+selectTargetCols+`
		FROM sync_targets st
		LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
		WHERE st.id = $1
	`, targetID)
	return s.scanTargetDTO(row)
}

// ResumeTarget resumes a paused/error sync target.
func (s *Service) ResumeTarget(ctx context.Context, targetID string) (SyncTargetDTO, error) {
	if _, err := s.txr.Pool().Exec(ctx, `
		UPDATE sync_targets SET enabled = TRUE, status = 'idle', updated_at = NOW() WHERE id = $1
	`, targetID); err != nil {
		return SyncTargetDTO{}, err
	}
	row := s.txr.Pool().QueryRow(ctx, `
		SELECT `+selectTargetCols+`
		FROM sync_targets st
		LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
		WHERE st.id = $1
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
	ID                 string
	EndpointID         *string
	SubPath            string
	DriverType         string
	Mode               string
	ScopeMode          string
	SpaceIDs           []string
	OnSpaceTrash       string
	LinkRender         string
	NeedsFullReconcile bool
	RetentionKeepLast  int
	Retention          RetentionPolicy
	EncPolicy          EncryptionPolicy
	DriverCfg          storage.DriverConfig
}

func (s *Service) loadTargetDriver(ctx context.Context, targetID string) (storage.SyncTargetDriver, targetInternal, error) {
	var ti targetInternal
	var retRaw, encPolRaw, targetEncCfg, epEncCfg []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT st.id, st.endpoint_id, st.sub_path, st.driver_type, st.mode, st.scope_mode, st.space_ids,
		       st.on_space_trash, st.link_render_mode, st.needs_full_reconcile, st.retention_keep_last,
		       st.retention_policy_json, st.encryption_policy_json, st.driver_config_encrypted,
		       se.driver_config_encrypted
		FROM sync_targets st
		LEFT JOIN storage_endpoints se ON se.id = st.endpoint_id
		WHERE st.id = $1
	`, targetID).Scan(&ti.ID, &ti.EndpointID, &ti.SubPath, &ti.DriverType, &ti.Mode, &ti.ScopeMode,
		&ti.SpaceIDs, &ti.OnSpaceTrash, &ti.LinkRender, &ti.NeedsFullReconcile, &ti.RetentionKeepLast,
		&retRaw, &encPolRaw, &targetEncCfg, &epEncCfg)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ti, errs.New(errs.ErrNotFound, "sync target not found")
	}
	if err != nil {
		return nil, ti, err
	}
	var plain []byte
	if ti.EndpointID != nil {
		plain, err = s.keys.DecryptEnvelope("storage_endpoints", *ti.EndpointID, "driver_config_encrypted", epEncCfg)
	} else {
		plain, err = s.keys.DecryptEnvelope("sync_targets", ti.ID, "driver_config_encrypted", targetEncCfg)
	}
	if err != nil {
		return nil, ti, err
	}
	var baseCfg storage.DriverConfig
	if err := json.Unmarshal(plain, &baseCfg); err != nil {
		return nil, ti, err
	}
	ti.DriverCfg = ComposeDriverConfig(ti.DriverType, baseCfg, ti.SubPath)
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
	var retRaw, encPolRaw, targetEncCfg, epEncCfg []byte
	err := row.Scan(&dto.ID, &dto.EndpointID, &dto.EndpointName, &dto.SubPath, &dto.Name,
		&dto.DriverType, &dto.Mode, &dto.Direction, &dto.ScopeMode, &dto.SpaceIDs,
		&dto.OnSpaceTrash, &dto.LinkRenderMode, &dto.Enabled, &dto.Status,
		&dto.NeedsFullReconcile, &dto.DebounceSec, &dto.ReconcileCron,
		&dto.SchedulePreset, &dto.RetentionKeepLast, &retRaw, &encPolRaw,
		&targetEncCfg, &epEncCfg, &dto.LastRunAt, &dto.CreatedAt, &dto.UpdatedAt)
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
	var plain []byte
	var dErr error
	if dto.EndpointID != nil && len(epEncCfg) > 0 {
		plain, dErr = s.keys.DecryptEnvelope("storage_endpoints", *dto.EndpointID, "driver_config_encrypted", epEncCfg)
	} else if len(targetEncCfg) > 1 {
		plain, dErr = s.keys.DecryptEnvelope("sync_targets", dto.ID, "driver_config_encrypted", targetEncCfg)
	}
	if dErr == nil && len(plain) > 0 {
		var baseCfg storage.DriverConfig
		if json.Unmarshal(plain, &baseCfg) == nil {
			composed := ComposeDriverConfig(dto.DriverType, baseCfg, dto.SubPath)
			dto.EndpointSummary = summarizeDriverConfig(dto.DriverType, composed)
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
