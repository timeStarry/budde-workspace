package syncsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
)

// CleanSubPath normalizes and validates a relative policy sub-path inside a storage endpoint.
func CleanSubPath(raw string) (string, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if s == "" {
		return "", nil
	}
	if strings.ContainsRune(s, 0) || strings.ContainsRune(s, ':') || strings.Contains(s, "//") {
		return "", errs.New(errs.ErrValidationFailed, "sub_path contains invalid characters")
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	if len(s) > 200 {
		return "", errs.New(errs.ErrValidationFailed, "sub_path must be at most 200 characters")
	}
	parts := strings.Split(s, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", errs.New(errs.ErrValidationFailed, "sub_path must not contain empty, '.' or '..' segments")
		}
		cleaned = append(cleaned, p)
	}
	return strings.Join(cleaned, "/"), nil
}

// ComposeDriverConfig derives a policy-scoped driver config by appending subPath onto endpoint base config.
func ComposeDriverConfig(driverType string, base storage.DriverConfig, subPath string) storage.DriverConfig {
	out := base
	sp := strings.Trim(strings.ReplaceAll(strings.TrimSpace(subPath), "\\", "/"), "/")
	if sp == "" {
		return out
	}
	if driverType == "local_fs" {
		out.RootPath = filepath.Join(out.RootPath, filepath.FromSlash(sp))
	} else {
		bp := strings.Trim(strings.TrimSpace(out.Prefix), "/")
		if bp == "" {
			out.Prefix = sp
		} else {
			out.Prefix = bp + "/" + sp
		}
	}
	return out
}

func summarizeDriverConfig(driverType string, cfg storage.DriverConfig) string {
	if driverType == "local_fs" {
		return cfg.RootPath
	}
	ep := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	pathStyle := storage.ResolvePathStyle(ep, cfg.UsePathStyle)
	var base string
	if pathStyle {
		base = fmt.Sprintf("%s/%s", ep, cfg.Bucket)
	} else {
		scheme := "https"
		rest := ep
		if idx := strings.Index(ep, "://"); idx > 0 {
			scheme = ep[:idx]
			rest = ep[idx+3:]
		}
		if strings.HasPrefix(strings.ToLower(rest), strings.ToLower(cfg.Bucket)+".") {
			base = fmt.Sprintf("%s://%s", scheme, rest)
		} else {
			base = fmt.Sprintf("%s://%s.%s", scheme, cfg.Bucket, rest)
		}
	}
	pfx := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if pfx != "" {
		return base + "/" + pfx
	}
	return base
}

func buildEndpointPreview(driverType string, cfg storage.DriverConfig) StorageEndpointConfigPreview {
	if driverType == "local_fs" {
		return StorageEndpointConfigPreview{RootPath: cfg.RootPath}
	}
	pathStyle := storage.ResolvePathStyle(cfg.Endpoint, cfg.UsePathStyle)
	timeoutSec := cfg.TimeoutSeconds
	if timeoutSec == 0 {
		timeoutSec = 30
	}
	return StorageEndpointConfigPreview{
		Endpoint:           cfg.Endpoint,
		Region:             cfg.Region,
		Bucket:             cfg.Bucket,
		Prefix:             cfg.Prefix,
		UsePathStyle:       &pathStyle,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		TimeoutSeconds:     timeoutSec,
		HasCredentials:     cfg.AccessKeyID != "" && cfg.SecretAccessKey != "",
	}
}

// ListEndpoints returns all reusable Layer-1 storage endpoints with reference counts.
func (s *Service) ListEndpoints(ctx context.Context) ([]StorageEndpointDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT se.id, se.name, se.driver_type, se.driver_config_encrypted,
		       COUNT(st.id)::int AS policy_count, se.created_at, se.updated_at
		FROM storage_endpoints se
		LEFT JOIN sync_targets st ON st.endpoint_id = se.id
		GROUP BY se.id
		ORDER BY se.created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StorageEndpointDTO, 0)
	for rows.Next() {
		dto, err := s.scanEndpointDTO(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

// CreateEndpoint validates, envelope-encrypts, and stores a new Layer-1 storage endpoint.
func (s *Service) CreateEndpoint(ctx context.Context, req CreateStorageEndpointRequest, actor workspace.Actor) (StorageEndpointDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return StorageEndpointDTO{}, errs.New(errs.ErrValidationFailed, "storage endpoint name must be 1..80 characters")
	}
	if req.DriverType != "local_fs" && req.DriverType != "s3_compatible" {
		return StorageEndpointDTO{}, errs.New(errs.ErrValidationFailed, "driver_type must be local_fs or s3_compatible")
	}
	var drvCfg storage.DriverConfig
	if err := json.Unmarshal(req.DriverConfig, &drvCfg); err != nil {
		return StorageEndpointDTO{}, errs.New(errs.ErrValidationFailed, "invalid driver_config JSON")
	}
	drv, err := s.openDriver(req.DriverType, drvCfg)
	if err != nil {
		return StorageEndpointDTO{}, err
	}
	_ = drv.Close()

	epID := id.NewULID()
	cfgJSON, _ := json.Marshal(drvCfg)
	encCfg, err := s.keys.EncryptEnvelope("storage_endpoints", epID, "driver_config_encrypted", cfgJSON)
	if err != nil {
		return StorageEndpointDTO{}, err
	}

	var dto StorageEndpointDTO
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			INSERT INTO storage_endpoints (id, name, driver_type, driver_config_encrypted)
			VALUES ($1, $2, $3, $4)
			RETURNING id, name, driver_type, driver_config_encrypted, 0 AS policy_count, created_at, updated_at
		`, epID, name, req.DriverType, encCfg)
		var scanErr error
		dto, scanErr = s.scanEndpointDTO(row)
		if scanErr != nil {
			return scanErr
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, outcome, details_json)
			VALUES ($1, 'storage_endpoint_created', $2, $3, 'allowed', $4)
		`, id.NewULID(), actor.Type, actor.ID, fmt.Sprintf(`{"endpoint_id":%q,"driver_type":%q}`, epID, req.DriverType))
		return nil
	})
	return dto, err
}

// UpdateEndpoint updates endpoint metadata/connection config; empty S3 credentials preserve existing secrets.
func (s *Service) UpdateEndpoint(ctx context.Context, endpointID string, req UpdateStorageEndpointRequest, actor workspace.Actor) (StorageEndpointDTO, error) {
	var dto StorageEndpointDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var curName, curDriver string
		var curEnc []byte
		if err := tx.QueryRow(ctx, `
			SELECT name, driver_type, driver_config_encrypted
			FROM storage_endpoints WHERE id = $1 FOR UPDATE
		`, endpointID).Scan(&curName, &curDriver, &curEnc); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "storage endpoint not found")
			}
			return err
		}

		nextName := curName
		if trimmed := strings.TrimSpace(req.Name); trimmed != "" {
			if len([]rune(trimmed)) > 80 {
				return errs.New(errs.ErrValidationFailed, "storage endpoint name must be 1..80 characters")
			}
			nextName = trimmed
		}

		nextEnc := curEnc
		if len(req.DriverConfig) > 0 && string(req.DriverConfig) != "null" {
			var nextCfg storage.DriverConfig
			if err := json.Unmarshal(req.DriverConfig, &nextCfg); err != nil {
				return errs.New(errs.ErrValidationFailed, "invalid driver_config JSON")
			}
			// Preserve existing S3 credentials/CA when omitted on edit.
			if curDriver == "s3_compatible" {
				if plain, dErr := s.keys.DecryptEnvelope("storage_endpoints", endpointID, "driver_config_encrypted", curEnc); dErr == nil {
					var prevCfg storage.DriverConfig
					if json.Unmarshal(plain, &prevCfg) == nil {
						if strings.TrimSpace(nextCfg.AccessKeyID) == "" {
							nextCfg.AccessKeyID = prevCfg.AccessKeyID
						}
						if strings.TrimSpace(nextCfg.SecretAccessKey) == "" {
							nextCfg.SecretAccessKey = prevCfg.SecretAccessKey
						}
						if strings.TrimSpace(nextCfg.CustomCAPEM) == "" {
							nextCfg.CustomCAPEM = prevCfg.CustomCAPEM
						}
					}
				}
			}
			drv, err := s.openDriver(curDriver, nextCfg)
			if err != nil {
				return err
			}
			_ = drv.Close()
			cfgJSON, _ := json.Marshal(nextCfg)
			nextEnc, err = s.keys.EncryptEnvelope("storage_endpoints", endpointID, "driver_config_encrypted", cfgJSON)
			if err != nil {
				return err
			}
		}

		var policyCount int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM sync_targets WHERE endpoint_id = $1`, endpointID).Scan(&policyCount)

		row := tx.QueryRow(ctx, `
			UPDATE storage_endpoints
			SET name = $2, driver_config_encrypted = $3, updated_at = NOW()
			WHERE id = $1
			RETURNING id, name, driver_type, driver_config_encrypted, $4::int AS policy_count, created_at, updated_at
		`, endpointID, nextName, nextEnc, policyCount)
		var scanErr error
		dto, scanErr = s.scanEndpointDTO(row)
		if scanErr != nil {
			return scanErr
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, outcome, details_json)
			VALUES ($1, 'storage_endpoint_updated', $2, $3, 'allowed', $4)
		`, id.NewULID(), actor.Type, actor.ID, fmt.Sprintf(`{"endpoint_id":%q}`, endpointID))
		return nil
	})
	return dto, err
}

// DeleteEndpoint removes a storage endpoint only when no policies reference it.
func (s *Service) DeleteEndpoint(ctx context.Context, endpointID string) error {
	var refCount int
	if err := s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM sync_targets WHERE endpoint_id = $1`, endpointID).Scan(&refCount); err != nil {
		return err
	}
	if refCount > 0 {
		return errs.New(errs.ErrStorageEndpointInUse, "storage endpoint is referenced by existing sync policies; delete those policies first")
	}
	tag, err := s.txr.Pool().Exec(ctx, `DELETE FROM storage_endpoints WHERE id = $1`, endpointID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errs.New(errs.ErrNotFound, "storage endpoint not found")
	}
	return nil
}

// TestEndpointConnection executes the 4-step diagnostic probe directly on a storage endpoint.
func (s *Service) TestEndpointConnection(ctx context.Context, endpointID string) (storage.ConnectionDiagnostic, error) {
	driverType, cfg, _, err := s.loadEndpointConfig(ctx, endpointID)
	if err != nil {
		return storage.ConnectionDiagnostic{
			OK: false,
			Steps: []storage.DiagnosticStep{
				{Step: "reachability", OK: false, Message: err.Error()},
			},
		}, nil
	}
	drv, err := s.openDriver(driverType, cfg)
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

func (s *Service) loadEndpointConfig(ctx context.Context, endpointID string) (driverType string, cfg storage.DriverConfig, name string, err error) {
	var encCfg []byte
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT name, driver_type, driver_config_encrypted
		FROM storage_endpoints WHERE id = $1
	`, endpointID).Scan(&name, &driverType, &encCfg)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", cfg, "", errs.New(errs.ErrNotFound, "storage endpoint not found")
	}
	if err != nil {
		return "", cfg, "", err
	}
	plain, err := s.keys.DecryptEnvelope("storage_endpoints", endpointID, "driver_config_encrypted", encCfg)
	if err != nil {
		return "", cfg, "", err
	}
	if err := json.Unmarshal(plain, &cfg); err != nil {
		return "", cfg, "", err
	}
	return driverType, cfg, name, nil
}

func (s *Service) scanEndpointDTO(row interface{ Scan(...any) error }) (StorageEndpointDTO, error) {
	var dto StorageEndpointDTO
	var encCfg []byte
	if err := row.Scan(&dto.ID, &dto.Name, &dto.DriverType, &encCfg, &dto.PolicyCount, &dto.CreatedAt, &dto.UpdatedAt); err != nil {
		return dto, err
	}
	if plain, dErr := s.keys.DecryptEnvelope("storage_endpoints", dto.ID, "driver_config_encrypted", encCfg); dErr == nil {
		var cfg storage.DriverConfig
		if json.Unmarshal(plain, &cfg) == nil {
			dto.EndpointSummary = summarizeDriverConfig(dto.DriverType, cfg)
			dto.ConfigPreview = buildEndpointPreview(dto.DriverType, cfg)
		}
	}
	return dto, nil
}
