package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

const MaxBatchItems = 500

// Service implements PRD-03 optional orthogonal lifecycle management.
type Service struct {
	txr    *postgres.TxRunner
	nodes  *workspace.NodeService
	events workspace.EventPublisher
}

// NewService constructs a lifecycle Service.
func NewService(txr *postgres.TxRunner, nodes *workspace.NodeService, events workspace.EventPublisher) *Service {
	return &Service{txr: txr, nodes: nodes, events: events}
}

type spaceGuardInfo struct {
	ID            string
	Status        space.Status
	LifecycleOn   bool
	ConfigVersion int
}

func loadSpaceGuard(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, spaceID string, forUpdate bool) (spaceGuardInfo, error) {
	sql := `SELECT id, status, enabled_modules, lifecycle_config_version FROM spaces WHERE id = $1`
	if forUpdate {
		sql += ` FOR UPDATE`
	}
	var info spaceGuardInfo
	var modRaw []byte
	err := q.QueryRow(ctx, sql, spaceID).Scan(&info.ID, &info.Status, &modRaw, &info.ConfigVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return info, errs.New(errs.ErrNotFound, "space not found")
	}
	if err != nil {
		return info, err
	}
	var mods space.EnabledModules
	_ = json.Unmarshal(modRaw, &mods)
	info.LifecycleOn = mods.Lifecycle
	return info, nil
}

func requireLifecycleRead(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, spaceID string) (spaceGuardInfo, error) {
	info, err := loadSpaceGuard(ctx, q, spaceID, false)
	if err != nil {
		return info, err
	}
	if info.Status == space.StatusTrashed {
		return info, errs.New(errs.ErrNotFound, "space not found")
	}
	if !info.LifecycleOn {
		return info, errs.New(errs.ErrSpaceModuleDisabled, "lifecycle module is disabled in this space")
	}
	return info, nil
}

func requireLifecycleWrite(ctx context.Context, tx pgx.Tx, spaceID string) (spaceGuardInfo, error) {
	info, err := loadSpaceGuard(ctx, tx, spaceID, true)
	if err != nil {
		return info, err
	}
	if info.Status == space.StatusTrashed {
		return info, errs.New(errs.ErrNotFound, "space not found")
	}
	if info.Status == space.StatusArchived {
		return info, errs.New(errs.ErrSpaceArchivedReadOnly, "archived space is read-only")
	}
	if !info.LifecycleOn {
		return info, errs.New(errs.ErrSpaceModuleDisabled, "lifecycle module is disabled in this space")
	}
	return info, nil
}

// EnsureDefaultConfigTx seeds the 3 neutral default ItemTypes + Stages if the space has none.
func (s *Service) EnsureDefaultConfigTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	var cnt int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM item_types WHERE space_id = $1`, spaceID).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	for _, tpl := range dl.DefaultTemplates() {
		typeID := id.NewULID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO item_types (id, space_id, slug, name, color_token, icon, default_review_days, sort_order, is_default)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, typeID, spaceID, tpl.Slug, tpl.Name, tpl.ColorToken, tpl.Icon, tpl.DefaultReviewDays, tpl.SortOrder, tpl.IsDefault); err != nil {
			return err
		}
		for _, st := range tpl.Stages {
			if _, err := tx.Exec(ctx, `
				INSERT INTO lifecycle_stages (id, space_id, item_type_id, slug, name, color_token, sort_order, is_initial)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, id.NewULID(), spaceID, typeID, st.Slug, st.Name, st.ColorToken, st.SortOrder, st.IsInitial); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = GREATEST(lifecycle_config_version, 1) WHERE id = $1`, spaceID)
	return err
}

// GetConfig returns the lifecycle configuration for a space.
// When allowDisabled is true (used by MCP get_lifecycle_config), returns empty list with lifecycle_enabled=false.
func (s *Service) GetConfig(ctx context.Context, spaceID string, allowDisabled bool) (ConfigResponse, error) {
	info, err := loadSpaceGuard(ctx, s.txr.Pool(), spaceID, false)
	if err != nil {
		return ConfigResponse{}, err
	}
	if info.Status == space.StatusTrashed {
		return ConfigResponse{}, errs.New(errs.ErrNotFound, "space not found")
	}
	if !info.LifecycleOn {
		if allowDisabled {
			return ConfigResponse{
				SpaceID:          spaceID,
				LifecycleEnabled: false,
				ConfigVersion:    info.ConfigVersion,
				ItemTypes:        []ItemTypeDTO{},
			}, nil
		}
		return ConfigResponse{}, errs.New(errs.ErrSpaceModuleDisabled, "lifecycle module is disabled in this space")
	}

	tRows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, slug, name, color_token, icon, default_review_days, sort_order, is_default,
		       workflow_enabled, custom_fields
		FROM item_types WHERE space_id = $1 ORDER BY sort_order ASC, id ASC
	`, spaceID)
	if err != nil {
		return ConfigResponse{}, err
	}
	defer tRows.Close()

	types := make([]ItemTypeDTO, 0)
	byID := make(map[string]int)
	for tRows.Next() {
		var t ItemTypeDTO
		var cfRaw []byte
		if err := tRows.Scan(&t.ID, &t.SpaceID, &t.Slug, &t.Name, &t.ColorToken, &t.Icon, &t.DefaultReviewDays, &t.SortOrder, &t.IsDefault, &t.WorkflowEnabled, &cfRaw); err != nil {
			return ConfigResponse{}, err
		}
		t.CustomFields = decodeCustomFields(cfRaw)
		t.Stages = make([]StageDTO, 0)
		byID[t.ID] = len(types)
		types = append(types, t)
	}
	if err := tRows.Err(); err != nil {
		return ConfigResponse{}, err
	}

	sRows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, item_type_id, slug, name, color_token, sort_order, is_initial
		FROM lifecycle_stages WHERE space_id = $1 ORDER BY sort_order ASC, id ASC
	`, spaceID)
	if err != nil {
		return ConfigResponse{}, err
	}
	defer sRows.Close()
	for sRows.Next() {
		var st StageDTO
		if err := sRows.Scan(&st.ID, &st.SpaceID, &st.ItemTypeID, &st.Slug, &st.Name, &st.ColorToken, &st.SortOrder, &st.IsInitial); err != nil {
			return ConfigResponse{}, err
		}
		if idx, ok := byID[st.ItemTypeID]; ok {
			types[idx].Stages = append(types[idx].Stages, st)
		}
	}
	return ConfigResponse{
		SpaceID:          spaceID,
		LifecycleEnabled: true,
		ConfigVersion:    info.ConfigVersion,
		ItemTypes:        types,
	}, sRows.Err()
}

// CreateItemType creates a new ItemType with at least 1 stage (owner-only control plane).
func (s *Service) CreateItemType(ctx context.Context, spaceID string, req CreateTypeRequest) (ItemTypeDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 32 {
		return ItemTypeDTO{}, errs.New(errs.ErrValidationFailed, "type name must be 1..32 characters")
	}
	if err := dl.ValidateSlug(req.Slug); err != nil {
		return ItemTypeDTO{}, err
	}
	if err := dl.ValidateColorToken(req.ColorToken); err != nil {
		return ItemTypeDTO{}, err
	}
	if req.Icon == "" {
		req.Icon = "book-open"
	}
	if err := dl.ValidateIcon(req.Icon); err != nil {
		return ItemTypeDTO{}, err
	}
	if err := dl.ValidateDefaultReviewDays(req.DefaultReviewDays); err != nil {
		return ItemTypeDTO{}, err
	}
	if len(req.Stages) == 0 || len(req.Stages) > 12 {
		return ItemTypeDTO{}, errs.New(errs.ErrValidationFailed, "item type must define 1..12 stages")
	}

	var out ItemTypeDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var cnt int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM item_types WHERE space_id = $1`, spaceID).Scan(&cnt)
		if cnt >= 20 {
			return errs.New(errs.ErrValidationFailed, "space cannot exceed 20 item types")
		}
		isDefault := req.IsDefault || cnt == 0
		if isDefault {
			if _, err := tx.Exec(ctx, `UPDATE item_types SET is_default = FALSE WHERE space_id = $1 AND is_default = TRUE`, spaceID); err != nil {
				return err
			}
		}
		var maxSort int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM item_types WHERE space_id = $1`, spaceID).Scan(&maxSort)
		wfEnabled := true
		if req.WorkflowEnabled != nil {
			wfEnabled = *req.WorkflowEnabled
		}
		cf, cfErr := dl.ValidateCustomFields(req.CustomFields)
		if cfErr != nil {
			return cfErr
		}
		cfRaw, _ := json.Marshal(cf)
		typeID := id.NewULID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO item_types (id, space_id, slug, name, color_token, icon, default_review_days, sort_order, is_default, workflow_enabled, custom_fields)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, typeID, spaceID, req.Slug, name, req.ColorToken, req.Icon, req.DefaultReviewDays, maxSort+10, isDefault, wfEnabled, cfRaw); err != nil {
			return err
		}

		out = ItemTypeDTO{
			ID:                typeID,
			SpaceID:           spaceID,
			Slug:              req.Slug,
			Name:              name,
			ColorToken:        req.ColorToken,
			Icon:              req.Icon,
			DefaultReviewDays: req.DefaultReviewDays,
			SortOrder:         maxSort + 10,
			IsDefault:         isDefault,
			WorkflowEnabled:   wfEnabled,
			CustomFields:      cf,
			Stages:            make([]StageDTO, 0, len(req.Stages)),
		}
		hasInit := false
		for _, st := range req.Stages {
			if st.IsInitial {
				hasInit = true
				break
			}
		}
		for i, st := range req.Stages {
			sName := strings.TrimSpace(st.Name)
			if sName == "" || len([]rune(sName)) > 24 {
				return errs.New(errs.ErrValidationFailed, "stage name must be 1..24 characters")
			}
			if err := dl.ValidateSlug(st.Slug); err != nil {
				return err
			}
			color := st.ColorToken
			if color == "" {
				color = req.ColorToken
			}
			if err := dl.ValidateColorToken(color); err != nil {
				return err
			}
			isInit := st.IsInitial || (!hasInit && i == 0)
			if isInit {
				hasInit = true
			}
			order := st.SortOrder
			if order == 0 {
				order = (i + 1) * 10
			}
			stageID := id.NewULID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO lifecycle_stages (id, space_id, item_type_id, slug, name, color_token, sort_order, is_initial)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, stageID, spaceID, typeID, st.Slug, sName, color, order, isInit); err != nil {
				return err
			}
			out.Stages = append(out.Stages, StageDTO{
				ID: stageID, SpaceID: spaceID, ItemTypeID: typeID, Slug: st.Slug,
				Name: sName, ColorToken: color, SortOrder: order, IsInitial: isInit,
			})
		}
		_, err := tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
	return out, err
}

// UpdateItemType updates type metadata and recalculates inherited next_review_due_at in one set UPDATE.
func (s *Service) UpdateItemType(ctx context.Context, spaceID, typeID string, req UpdateTypeRequest) (ItemTypeDTO, error) {
	var out ItemTypeDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		guard, err := requireLifecycleWrite(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if req.ExpectedConfigVersion > 0 && req.ExpectedConfigVersion != guard.ConfigVersion {
			return errs.New(errs.ErrPolicyVersionConflict, "lifecycle_config_version mismatch")
		}
		var cfRaw []byte
		err = tx.QueryRow(ctx, `
			SELECT id, space_id, slug, name, color_token, icon, default_review_days, sort_order, is_default,
			       workflow_enabled, custom_fields
			FROM item_types WHERE id = $1 AND space_id = $2 FOR UPDATE
		`, typeID, spaceID).Scan(&out.ID, &out.SpaceID, &out.Slug, &out.Name, &out.ColorToken, &out.Icon, &out.DefaultReviewDays, &out.SortOrder, &out.IsDefault, &out.WorkflowEnabled, &cfRaw)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "item type not found")
		}
		if err != nil {
			return err
		}
		out.CustomFields = decodeCustomFields(cfRaw)
		if req.Name != nil {
			n := strings.TrimSpace(*req.Name)
			if n == "" || len([]rune(n)) > 32 {
				return errs.New(errs.ErrValidationFailed, "type name must be 1..32 characters")
			}
			out.Name = n
		}
		if req.ColorToken != nil {
			if err := dl.ValidateColorToken(*req.ColorToken); err != nil {
				return err
			}
			out.ColorToken = *req.ColorToken
		}
		if req.Icon != nil {
			if err := dl.ValidateIcon(*req.Icon); err != nil {
				return err
			}
			out.Icon = *req.Icon
		}
		recalcDue := false
		if req.ClearReviewDays {
			out.DefaultReviewDays = nil
			recalcDue = true
		} else if req.DefaultReviewDays != nil {
			if err := dl.ValidateDefaultReviewDays(req.DefaultReviewDays); err != nil {
				return err
			}
			out.DefaultReviewDays = req.DefaultReviewDays
			recalcDue = true
		}
		if req.SortOrder != nil {
			out.SortOrder = *req.SortOrder
		}
		if req.IsDefault != nil && *req.IsDefault && !out.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE item_types SET is_default = FALSE WHERE space_id = $1 AND is_default = TRUE`, spaceID); err != nil {
				return err
			}
			out.IsDefault = true
		}
		if req.WorkflowEnabled != nil {
			out.WorkflowEnabled = *req.WorkflowEnabled
		}
		if req.CustomFieldsSet {
			cf, cfErr := dl.ValidateCustomFields(req.CustomFields)
			if cfErr != nil {
				return cfErr
			}
			out.CustomFields = cf
		}
		newCFRaw, _ := json.Marshal(out.CustomFields)
		if _, err := tx.Exec(ctx, `
			UPDATE item_types SET name=$2, color_token=$3, icon=$4, default_review_days=$5, sort_order=$6, is_default=$7,
			    workflow_enabled=$8, custom_fields=$9, updated_at=NOW()
			WHERE id = $1
		`, out.ID, out.Name, out.ColorToken, out.Icon, out.DefaultReviewDays, out.SortOrder, out.IsDefault, out.WorkflowEnabled, newCFRaw); err != nil {
			return err
		}
		if recalcDue {
			if out.DefaultReviewDays == nil {
				_, err = tx.Exec(ctx, `
					UPDATE node_lifecycles SET next_review_due_at = NULL, updated_at = NOW()
					WHERE space_id = $1 AND item_type_id = $2 AND status = 'active' AND review_mode = 'inherit'
				`, spaceID, out.ID)
			} else {
				_, err = tx.Exec(ctx, `
					UPDATE node_lifecycles SET next_review_due_at = last_reviewed_at + ($3 * INTERVAL '1 day'), updated_at = NOW()
					WHERE space_id = $1 AND item_type_id = $2 AND status = 'active' AND review_mode = 'inherit'
				`, spaceID, out.ID, *out.DefaultReviewDays)
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
	return out, err
}

// CreateStage appends a new stage to an ItemType (<= 12 stages per type).
func (s *Service) CreateStage(ctx context.Context, spaceID string, req CreateStageRequest) (StageDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 24 {
		return StageDTO{}, errs.New(errs.ErrValidationFailed, "stage name must be 1..24 characters")
	}
	if err := dl.ValidateSlug(req.Slug); err != nil {
		return StageDTO{}, err
	}
	var out StageDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var typeColor string
		if err := tx.QueryRow(ctx, `SELECT color_token FROM item_types WHERE id = $1 AND space_id = $2 FOR UPDATE`, req.ItemTypeID, spaceID).Scan(&typeColor); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "item type not found")
			}
			return err
		}
		var cnt, maxSort int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(sort_order), 0) FROM lifecycle_stages WHERE item_type_id = $1`, req.ItemTypeID).Scan(&cnt, &maxSort)
		if cnt >= 12 {
			return errs.New(errs.ErrValidationFailed, "item type cannot exceed 12 stages")
		}
		color := req.ColorToken
		if color == "" {
			color = typeColor
		}
		if err := dl.ValidateColorToken(color); err != nil {
			return err
		}
		if req.IsInitial {
			if _, err := tx.Exec(ctx, `UPDATE lifecycle_stages SET is_initial = FALSE WHERE item_type_id = $1 AND is_initial = TRUE`, req.ItemTypeID); err != nil {
				return err
			}
		}
		order := req.SortOrder
		if order == 0 {
			order = maxSort + 10
		}
		stageID := id.NewULID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_stages (id, space_id, item_type_id, slug, name, color_token, sort_order, is_initial)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, stageID, spaceID, req.ItemTypeID, req.Slug, name, color, order, req.IsInitial); err != nil {
			return err
		}
		out = StageDTO{ID: stageID, SpaceID: spaceID, ItemTypeID: req.ItemTypeID, Slug: req.Slug, Name: name, ColorToken: color, SortOrder: order, IsInitial: req.IsInitial}
		_, err := tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
	return out, err
}

// UpdateStage updates a LifecycleStage metadata or promotes is_initial.
func (s *Service) UpdateStage(ctx context.Context, spaceID, stageID string, req UpdateStageRequest) (StageDTO, error) {
	var out StageDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		guard, err := requireLifecycleWrite(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if req.ExpectedConfigVersion > 0 && req.ExpectedConfigVersion != guard.ConfigVersion {
			return errs.New(errs.ErrPolicyVersionConflict, "lifecycle_config_version mismatch")
		}
		err = tx.QueryRow(ctx, `
			SELECT id, space_id, item_type_id, slug, name, color_token, sort_order, is_initial
			FROM lifecycle_stages WHERE id = $1 AND space_id = $2 FOR UPDATE
		`, stageID, spaceID).Scan(&out.ID, &out.SpaceID, &out.ItemTypeID, &out.Slug, &out.Name, &out.ColorToken, &out.SortOrder, &out.IsInitial)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "stage not found")
		}
		if err != nil {
			return err
		}
		if req.Name != nil {
			n := strings.TrimSpace(*req.Name)
			if n == "" || len([]rune(n)) > 24 {
				return errs.New(errs.ErrValidationFailed, "stage name must be 1..24 characters")
			}
			out.Name = n
		}
		if req.ColorToken != nil {
			if err := dl.ValidateColorToken(*req.ColorToken); err != nil {
				return err
			}
			out.ColorToken = *req.ColorToken
		}
		if req.SortOrder != nil {
			out.SortOrder = *req.SortOrder
		}
		if req.IsInitial != nil && *req.IsInitial && !out.IsInitial {
			if _, err := tx.Exec(ctx, `UPDATE lifecycle_stages SET is_initial = FALSE WHERE item_type_id = $1 AND is_initial = TRUE`, out.ItemTypeID); err != nil {
				return err
			}
			out.IsInitial = true
		}
		if _, err := tx.Exec(ctx, `
			UPDATE lifecycle_stages SET name=$2, color_token=$3, sort_order=$4, is_initial=$5, updated_at=NOW()
			WHERE id = $1
		`, out.ID, out.Name, out.ColorToken, out.SortOrder, out.IsInitial); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
	return out, err
}

// GetStageUsage returns mutually exclusive reference buckets for a stage.
func (s *Service) GetStageUsage(ctx context.Context, spaceID, stageID string) (StageUsageResponse, error) {
	info, err := requireLifecycleRead(ctx, s.txr.Pool(), spaceID)
	if err != nil {
		return StageUsageResponse{}, err
	}
	var out StageUsageResponse
	out.ConfigVersion = info.ConfigVersion
	if err := s.txr.Pool().QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'active' AND nl.stage_id = $2),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'paused' AND nl.stage_id = $2),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'done' AND nl.stage_id = $2),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'archived' AND nl.previous_stage_id = $2),
			COUNT(*) FILTER (WHERE n.deleted_at IS NOT NULL AND (nl.stage_id = $2 OR nl.previous_stage_id = $2))
		FROM node_lifecycles nl
		JOIN nodes n ON n.id = nl.node_id
		WHERE nl.space_id = $1
	`, spaceID, stageID).Scan(
		&out.Usage.Active, &out.Usage.Paused, &out.Usage.Done,
		&out.Usage.ArchivedPrevious, &out.Usage.Trashed,
	); err != nil {
		return StageUsageResponse{}, err
	}
	out.Usage.Total = out.Usage.Active + out.Usage.Paused + out.Usage.Done + out.Usage.ArchivedPrevious + out.Usage.Trashed
	return out, nil
}

// GetTypeUsage returns mutually exclusive reference buckets for an item type.
func (s *Service) GetTypeUsage(ctx context.Context, spaceID, typeID string) (TypeUsageResponse, error) {
	info, err := requireLifecycleRead(ctx, s.txr.Pool(), spaceID)
	if err != nil {
		return TypeUsageResponse{}, err
	}
	var out TypeUsageResponse
	out.ConfigVersion = info.ConfigVersion
	if err := s.txr.Pool().QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'pool'),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'active'),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'paused'),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'done'),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'archived' AND nl.previous_status IN ('active','paused','done')),
			COUNT(*) FILTER (WHERE n.deleted_at IS NULL AND nl.status = 'archived' AND nl.previous_status = 'pool'),
			COUNT(*) FILTER (WHERE n.deleted_at IS NOT NULL)
		FROM node_lifecycles nl
		JOIN nodes n ON n.id = nl.node_id
		WHERE nl.space_id = $1 AND nl.item_type_id = $2
	`, spaceID, typeID).Scan(
		&out.Usage.Pool, &out.Usage.Active, &out.Usage.Paused, &out.Usage.Done,
		&out.Usage.ArchivedPrevious, &out.Usage.ArchivedPool, &out.Usage.Trashed,
	); err != nil {
		return TypeUsageResponse{}, err
	}
	out.Usage.Total = out.Usage.Pool + out.Usage.Active + out.Usage.Paused + out.Usage.Done +
		out.Usage.ArchivedPrevious + out.Usage.ArchivedPool + out.Usage.Trashed
	return out, nil
}

// DeleteStageAtomic deletes a stage and atomically migrates both active and trashed rows.
func (s *Service) DeleteStageAtomic(ctx context.Context, spaceID, stageID string, req DeleteStageRequest, actor workspace.Actor) (int, int, error) {
	migrated := 0
	newCfgVer := 0
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		guard, err := requireLifecycleWrite(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if req.ExpectedConfigVersion > 0 && req.ExpectedConfigVersion != guard.ConfigVersion {
			return errs.New(errs.ErrPolicyVersionConflict, "lifecycle_config_version mismatch")
		}
		var typeID, slug string
		var isInitial bool
		err = tx.QueryRow(ctx, `
			SELECT item_type_id, slug, is_initial FROM lifecycle_stages
			WHERE id = $1 AND space_id = $2 FOR UPDATE
		`, stageID, spaceID).Scan(&typeID, &slug, &isInitial)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "stage not found")
		}
		if err != nil {
			return err
		}
		// Lock parent item_type to serialize stage additions/deletions.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM item_types WHERE id = $1 FOR UPDATE`, typeID); err != nil {
			return err
		}
		var stageCount int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM lifecycle_stages WHERE item_type_id = $1`, typeID).Scan(&stageCount)
		if stageCount <= 1 {
			return errs.New(errs.ErrLastStageCannotDelete, "cannot delete the last stage of an item type")
		}

		var refCount int
		_ = tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM node_lifecycles
			WHERE space_id = $1 AND (stage_id = $2 OR previous_stage_id = $2)
		`, spaceID, stageID).Scan(&refCount)

		if refCount > 0 && strings.TrimSpace(req.TargetStageID) == "" {
			return errs.WithDetails(errs.ErrMigrationRequired, "target_stage_id is required because stage is referenced", map[string]any{
				"stage_id":  stageID,
				"ref_count": refCount,
			})
		}

		if refCount > 0 {
			if req.TargetStageID == stageID {
				return errs.New(errs.ErrValidationFailed, "target_stage_id cannot be the stage being deleted")
			}
			var tgtOK bool
			_ = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM lifecycle_stages WHERE id = $1 AND space_id = $2 AND item_type_id = $3)
			`, req.TargetStageID, spaceID, typeID).Scan(&tgtOK)
			if !tgtOK {
				return errs.New(errs.ErrValidationFailed, "target_stage_id must belong to the same item type")
			}
			tag, err := tx.Exec(ctx, `
				UPDATE node_lifecycles
				SET stage_id = CASE WHEN stage_id = $2 THEN $3 ELSE stage_id END,
				    previous_stage_id = CASE WHEN previous_stage_id = $2 THEN $3 ELSE previous_stage_id END,
				    lifecycle_version = lifecycle_version + 1,
				    updated_at = NOW()
				WHERE space_id = $1 AND (stage_id = $2 OR previous_stage_id = $2)
			`, spaceID, stageID, req.TargetStageID)
			if err != nil {
				return err
			}
			migrated = int(tag.RowsAffected())
		}

		if isInitial {
			promoteID := req.TargetStageID
			if promoteID == "" {
				_ = tx.QueryRow(ctx, `
					SELECT id FROM lifecycle_stages WHERE item_type_id = $1 AND id <> $2
					ORDER BY sort_order ASC, id ASC LIMIT 1
				`, typeID, stageID).Scan(&promoteID)
			}
			if _, err := tx.Exec(ctx, `UPDATE lifecycle_stages SET is_initial = FALSE WHERE id = $1`, stageID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE lifecycle_stages SET is_initial = TRUE WHERE id = $1`, promoteID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `DELETE FROM lifecycle_stages WHERE id = $1`, stageID); err != nil {
			return err
		}

		toState, _ := json.Marshal(map[string]any{
			"deleted_stage_id": stageID,
			"slug":             slug,
			"target_stage_id":  req.TargetStageID,
			"migrated_count":   migrated,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, to_state, reason)
			VALUES ($1, $2, NULL, 'config_migrated', $3, $4, $5, 'stage deleted')
		`, id.NewULID(), spaceID, actor.Type, actor.ID, toState); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW()
			WHERE id = $1 RETURNING lifecycle_config_version
		`, spaceID).Scan(&newCfgVer)
	})
	return migrated, newCfgVer, err
}

// DeleteTypeAtomic deletes an ItemType using migrate_to_type, demote_to_pool, or detach_lifecycle.
func (s *Service) DeleteTypeAtomic(ctx context.Context, spaceID, typeID string, req DeleteTypeRequest, actor workspace.Actor) (int, int, error) {
	migrated := 0
	newCfgVer := 0
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		guard, err := requireLifecycleWrite(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if req.ExpectedConfigVersion > 0 && req.ExpectedConfigVersion != guard.ConfigVersion {
			return errs.New(errs.ErrPolicyVersionConflict, "lifecycle_config_version mismatch")
		}
		var slug string
		var isDefault bool
		err = tx.QueryRow(ctx, `SELECT slug, is_default FROM item_types WHERE id = $1 AND space_id = $2 FOR UPDATE`, typeID, spaceID).Scan(&slug, &isDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "item type not found")
		}
		if err != nil {
			return err
		}
		var refCount int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM node_lifecycles WHERE space_id = $1 AND item_type_id = $2`, spaceID, typeID).Scan(&refCount)
		if refCount > 0 {
			switch req.Strategy {
			case "migrate_to_type":
				if req.TargetItemTypeID == "" || req.TargetItemTypeID == typeID {
					return errs.New(errs.ErrValidationFailed, "valid target_item_type_id is required")
				}
				var tgtDefaultDays *int
				if err := tx.QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id = $1 AND space_id = $2`, req.TargetItemTypeID, spaceID).Scan(&tgtDefaultDays); err != nil {
					return errs.New(errs.ErrValidationFailed, "target_item_type_id not found in space")
				}
				fallbackStage := req.FallbackStageID
				if fallbackStage == "" {
					_ = tx.QueryRow(ctx, `SELECT id FROM lifecycle_stages WHERE item_type_id = $1 AND is_initial = TRUE`, req.TargetItemTypeID).Scan(&fallbackStage)
				}
				if fallbackStage == "" {
					return errs.New(errs.ErrValidationFailed, "target type has no stages")
				}
				// Apply explicit per-stage mapping entries first, then fallback for remaining rows.
				for oldStage, newStage := range req.StageMapping {
					var valid bool
					_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM lifecycle_stages WHERE id=$1 AND item_type_id=$2 AND space_id=$3)`, newStage, req.TargetItemTypeID, spaceID).Scan(&valid)
					if !valid {
						return errs.New(errs.ErrValidationFailed, "stage_mapping target does not belong to target type")
					}
					tag, err := tx.Exec(ctx, `
						UPDATE node_lifecycles
						SET item_type_id = $3,
						    stage_id = CASE WHEN stage_id = $4 THEN $5 ELSE stage_id END,
						    previous_stage_id = CASE WHEN previous_stage_id = $4 THEN $5 ELSE previous_stage_id END,
						    lifecycle_version = lifecycle_version + 1,
						    updated_at = NOW()
						WHERE space_id = $1 AND item_type_id = $2 AND (stage_id = $4 OR previous_stage_id = $4)
					`, spaceID, typeID, req.TargetItemTypeID, oldStage, newStage)
					if err != nil {
						return err
					}
					migrated += int(tag.RowsAffected())
				}
				tag, err := tx.Exec(ctx, `
					UPDATE node_lifecycles
					SET item_type_id = $3,
					    stage_id = CASE WHEN stage_id IS NOT NULL THEN $4 ELSE NULL END,
					    previous_stage_id = CASE WHEN previous_stage_id IS NOT NULL THEN $4 ELSE NULL END,
					    lifecycle_version = lifecycle_version + 1,
					    updated_at = NOW()
					WHERE space_id = $1 AND item_type_id = $2
				`, spaceID, typeID, req.TargetItemTypeID, fallbackStage)
				if err != nil {
					return err
				}
				migrated += int(tag.RowsAffected())
				if tgtDefaultDays == nil {
					_, _ = tx.Exec(ctx, `UPDATE node_lifecycles SET next_review_due_at = NULL WHERE space_id = $1 AND item_type_id = $2 AND status = 'active' AND review_mode = 'inherit'`, spaceID, req.TargetItemTypeID)
				} else {
					_, _ = tx.Exec(ctx, `UPDATE node_lifecycles SET next_review_due_at = last_reviewed_at + ($3 * INTERVAL '1 day') WHERE space_id = $1 AND item_type_id = $2 AND status = 'active' AND review_mode = 'inherit'`, spaceID, req.TargetItemTypeID, *tgtDefaultDays)
				}

			case "demote_to_pool":
				tag, err := tx.Exec(ctx, `
					UPDATE node_lifecycles
					SET status = 'pool', item_type_id = NULL, stage_id = NULL,
					    previous_status = NULL, previous_stage_id = NULL,
					    archived_at = NULL, completed_at = NULL,
					    is_pinned = FALSE, pinned_at = NULL, next_review_due_at = NULL,
					    lifecycle_version = lifecycle_version + 1, updated_at = NOW()
					WHERE space_id = $1 AND item_type_id = $2
				`, spaceID, typeID)
				if err != nil {
					return err
				}
				migrated = int(tag.RowsAffected())

			case "detach_lifecycle":
				tag, err := tx.Exec(ctx, `DELETE FROM node_lifecycles WHERE space_id = $1 AND item_type_id = $2`, spaceID, typeID)
				if err != nil {
					return err
				}
				migrated = int(tag.RowsAffected())

			default:
				return errs.WithDetails(errs.ErrMigrationRequired, "migration strategy required for referenced item type", map[string]any{
					"type_id":   typeID,
					"ref_count": refCount,
				})
			}
		}

		if isDefault {
			if _, err := tx.Exec(ctx, `UPDATE item_types SET is_default = FALSE WHERE id = $1`, typeID); err != nil {
				return err
			}
			var nextDefault string
			if err := tx.QueryRow(ctx, `SELECT id FROM item_types WHERE space_id = $1 AND id <> $2 ORDER BY sort_order ASC, id ASC LIMIT 1`, spaceID, typeID).Scan(&nextDefault); err == nil {
				_, _ = tx.Exec(ctx, `UPDATE item_types SET is_default = TRUE WHERE id = $1`, nextDefault)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM item_types WHERE id = $1`, typeID); err != nil {
			return err
		}
		toState, _ := json.Marshal(map[string]any{
			"deleted_type_id": typeID,
			"slug":            slug,
			"strategy":        req.Strategy,
			"migrated_count":  migrated,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, to_state, reason)
			VALUES ($1, $2, NULL, 'config_migrated', $3, $4, $5, 'item type deleted')
		`, id.NewULID(), spaceID, actor.Type, actor.ID, toState); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW()
			WHERE id = $1 RETURNING lifecycle_config_version
		`, spaceID).Scan(&newCfgVer)
	})
	return migrated, newCfgVer, err
}

// Capture creates a standard L0 markdown node and attaches NodeLifecycle (pool or active).
func (s *Service) Capture(ctx context.Context, spaceID string, req CaptureRequest, actor workspace.Actor) (workspace.NodeDetail, NodeLifecycleDTO, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "title must be 1..200 characters")
	}
	target := req.Target
	if target == "" {
		target = dl.StatusPool
	}
	if target != dl.StatusPool && target != dl.StatusActive {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "target must be pool or active")
	}
	pres := req.EntryPresentation
	if pres == "" {
		if req.ParentID != nil && *req.ParentID != "" {
			pres = dl.PresentationExpanded
		} else {
			pres = dl.PresentationCard
		}
	}
	if err := dl.ValidatePresentation(pres); err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}
	if _, err := requireLifecycleRead(ctx, s.txr.Pool(), spaceID); err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}
	var spInfo spaceGuardInfo
	if err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var err error
		spInfo, err = requireLifecycleWrite(ctx, tx, spaceID)
		return err
	}); err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}
	_ = spInfo

	// Pre-validate type/stage before creating the L0 node.
	var resolvedTypeID, resolvedStageID *string
	var defaultDays *int
	if target == dl.StatusActive {
		tid, sid, dd, err := s.resolveActiveTypeAndStage(ctx, spaceID, req.ItemTypeID, req.StageID)
		if err != nil {
			return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
		}
		resolvedTypeID, resolvedStageID, defaultDays = &tid, &sid, dd
	} else if req.ItemTypeID != nil && *req.ItemTypeID != "" {
		if err := s.txr.Pool().QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id = $1 AND space_id = $2`, *req.ItemTypeID, spaceID).Scan(&defaultDays); err != nil {
			return workspace.NodeDetail{}, NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "item_type_id not found in space")
		}
		tid := *req.ItemTypeID
		resolvedTypeID = &tid
	}

	reviewMode := req.ReviewMode
	if reviewMode == "" {
		reviewMode = dl.ReviewInherit
	}
	if err := dl.ValidateReviewMode(reviewMode, req.ReviewDaysOverride); err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}

	created, err := s.nodes.CreateNode(ctx, spaceID, workspace.CreateNodeRequest{
		ParentID:  req.ParentID,
		Title:     title,
		ContentMD: req.Body,
	}, actor)
	if err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}

	now := time.Now().UTC()
	_, nextDue := dl.ComputeReviewSchedule(target, reviewMode, req.ReviewDaysOverride, defaultDays, now)
	var enteredAt, pinnedAt *time.Time
	if target == dl.StatusActive {
		enteredAt = &now
	}
	if req.IsPinned {
		pinnedAt = &now
	}

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_lifecycles (
				node_id, space_id, status, entry_presentation, item_type_id, stage_id,
				is_pinned, pinned_at, review_mode, review_days_override,
				last_reviewed_at, next_review_due_at, entered_stage_at, enrolled_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$11,$11)
		`, created.ID, spaceID, string(target), string(pres), resolvedTypeID, resolvedStageID,
			req.IsPinned, pinnedAt, string(reviewMode), req.ReviewDaysOverride,
			now, nextDue, enteredAt); err != nil {
			return err
		}
		toState, _ := json.Marshal(map[string]any{"status": target, "entry_presentation": pres, "item_type_id": resolvedTypeID, "stage_id": resolvedStageID})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, to_state, reason)
			VALUES ($1, $2, $3, 'enrolled', $4, $5, $6, 'captured')
		`, id.NewULID(), spaceID, created.ID, actor.Type, actor.ID, toState); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "lifecycle.updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": created.ID, "status": target})
		}
		return nil
	})
	if err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}
	lc, err := s.GetNodeLifecycle(ctx, spaceID, created.ID)
	if err != nil {
		return workspace.NodeDetail{}, NodeLifecycleDTO{}, err
	}
	created.Lifecycle = lc
	return created, lc, nil
}

// Enroll attaches NodeLifecycle to an existing pure L0 node.
func (s *Service) Enroll(ctx context.Context, spaceID, nodeID string, req EnrollRequest, actor workspace.Actor) (NodeLifecycleDTO, error) {
	status := req.Status
	if status == "" {
		status = dl.StatusPool
	}
	if status != dl.StatusPool && status != dl.StatusActive {
		return NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "status must be pool or active")
	}
	reviewMode := req.ReviewMode
	if reviewMode == "" {
		reviewMode = dl.ReviewInherit
	}
	if err := dl.ValidateReviewMode(reviewMode, req.ReviewDaysOverride); err != nil {
		return NodeLifecycleDTO{}, err
	}

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var nSpace string
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1 FOR UPDATE`, nodeID).Scan(&nSpace, &deletedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			return err
		}
		if nSpace != spaceID {
			return errs.New(errs.ErrNotFound, "node not found in space")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be enrolled")
		}
		var exists bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_lifecycles WHERE node_id = $1)`, nodeID).Scan(&exists)
		if exists {
			return errs.New(errs.ErrAlreadyEnrolled, "node is already enrolled in lifecycle")
		}

		var typeID, stageID *string
		var defaultDays *int
		if status == dl.StatusActive {
			tid, sid, dd, err := resolveActiveTypeAndStageTx(ctx, tx, spaceID, req.ItemTypeID, req.StageID)
			if err != nil {
				return err
			}
			typeID, stageID, defaultDays = &tid, &sid, dd
		} else if req.ItemTypeID != nil && *req.ItemTypeID != "" {
			if err := tx.QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id = $1 AND space_id = $2`, *req.ItemTypeID, spaceID).Scan(&defaultDays); err != nil {
				return errs.New(errs.ErrValidationFailed, "item_type_id not found in space")
			}
			tid := *req.ItemTypeID
			typeID = &tid
		}
		now := time.Now().UTC()
		_, nextDue := dl.ComputeReviewSchedule(status, reviewMode, req.ReviewDaysOverride, defaultDays, now)
		var enteredAt, pinnedAt *time.Time
		if status == dl.StatusActive {
			enteredAt = &now
		}
		if req.IsPinned {
			pinnedAt = &now
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_lifecycles (
				node_id, space_id, status, entry_presentation, item_type_id, stage_id,
				is_pinned, pinned_at, review_mode, review_days_override,
				last_reviewed_at, next_review_due_at, entered_stage_at, enrolled_at, updated_at
			) VALUES ($1,$2,$3,'expanded',$4,$5,$6,$7,$8,$9,$10,$11,$12,$10,$10)
		`, nodeID, spaceID, string(status), typeID, stageID, req.IsPinned, pinnedAt, string(reviewMode), req.ReviewDaysOverride, now, nextDue, enteredAt); err != nil {
			return err
		}
		toState, _ := json.Marshal(map[string]any{"status": status, "item_type_id": typeID, "stage_id": stageID})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, to_state, reason)
			VALUES ($1, $2, $3, 'enrolled', $4, $5, $6, 'enrolled existing node')
		`, id.NewULID(), spaceID, nodeID, actor.Type, actor.ID, toState); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "lifecycle.updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": nodeID, "status": status})
		}
		return nil
	})
	if err != nil {
		return NodeLifecycleDTO{}, err
	}
	return s.GetNodeLifecycle(ctx, spaceID, nodeID)
}

// Detach removes NodeLifecycle cleanly while keeping the L0 node 100% untouched.
func (s *Service) Detach(ctx context.Context, spaceID, nodeID string, expectedVersion int, actor workspace.Actor) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var curVer int
		var curStatus string
		err := tx.QueryRow(ctx, `
			SELECT nl.lifecycle_version, nl.status FROM node_lifecycles nl
			JOIN nodes n ON n.id = nl.node_id
			WHERE nl.node_id = $1 AND nl.space_id = $2 FOR UPDATE OF nl
		`, nodeID, spaceID).Scan(&curVer, &curStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotEnrolled, "node is not enrolled in lifecycle")
		}
		if err != nil {
			return err
		}
		if expectedVersion > 0 && curVer != expectedVersion {
			return errs.WithDetails(errs.ErrLifecycleVersionConflict, "lifecycle_version mismatch", map[string]any{"current_version": curVer})
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_lifecycles WHERE node_id = $1`, nodeID); err != nil {
			return err
		}
		fromState, _ := json.Marshal(map[string]any{"status": curStatus})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, from_state, reason)
			VALUES ($1, $2, $3, 'detached', $4, $5, $6, 'detached to pure document')
		`, id.NewULID(), spaceID, nodeID, actor.Type, actor.ID, fromState); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "lifecycle.detached", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": nodeID})
		}
		return nil
	})
}

// Update applies OCC-guarded status/stage/type/pin/review/presentation transitions.
func (s *Service) Update(ctx context.Context, spaceID, nodeID string, req UpdateLifecycleRequest, actor workspace.Actor) (NodeLifecycleDTO, error) {
	if req.ExpectedLifecycleVersion < 1 {
		return NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "expected_lifecycle_version must be >= 1")
	}
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var curStatus, curPres, curReviewMode string
		var curTypeID, curStageID, prevStatus, prevStageID *string
		var curOverride *int
		var curPinned bool
		var curPinnedAt, curEnteredAt, curCompletedAt, curArchivedAt *time.Time
		var curLastRev time.Time
		var curVer int
		var deletedAt *time.Time

		err := tx.QueryRow(ctx, `
			SELECT nl.status, nl.entry_presentation, nl.item_type_id, nl.stage_id,
			       nl.previous_status, nl.previous_stage_id, nl.is_pinned, nl.pinned_at,
			       nl.review_mode, nl.review_days_override, nl.last_reviewed_at,
			       nl.entered_stage_at, nl.completed_at, nl.archived_at, nl.lifecycle_version, n.deleted_at
			FROM node_lifecycles nl
			JOIN nodes n ON n.id = nl.node_id
			WHERE nl.node_id = $1 AND nl.space_id = $2
			FOR UPDATE OF nl
		`, nodeID, spaceID).Scan(
			&curStatus, &curPres, &curTypeID, &curStageID,
			&prevStatus, &prevStageID, &curPinned, &curPinnedAt,
			&curReviewMode, &curOverride, &curLastRev,
			&curEnteredAt, &curCompletedAt, &curArchivedAt, &curVer, &deletedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotEnrolled, "node is not enrolled in lifecycle")
		}
		if err != nil {
			return err
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node lifecycle cannot be updated")
		}
		if curVer != req.ExpectedLifecycleVersion {
			return errs.WithDetails(errs.ErrLifecycleVersionConflict, "expected_lifecycle_version mismatch", map[string]any{
				"expected_lifecycle_version": req.ExpectedLifecycleVersion,
				"current_lifecycle_version":  curVer,
			})
		}

		now := time.Now().UTC()
		nextStatus := dl.Status(curStatus)
		if req.Status != nil {
			if err := dl.ValidateTransition(dl.Status(curStatus), *req.Status); err != nil {
				return err
			}
			nextStatus = *req.Status
		}
		nextPres := dl.EntryPresentation(curPres)
		if req.EntryPresentation != nil {
			if err := dl.ValidatePresentation(*req.EntryPresentation); err != nil {
				return err
			}
			// One-way card -> expanded rule (PRD-03 §4.2)
			if curPres == string(dl.PresentationExpanded) && *req.EntryPresentation == dl.PresentationCard {
				return errs.New(errs.ErrInvalidLifecycleTransition, "expanded document cannot revert to card presentation")
			}
			nextPres = *req.EntryPresentation
		}
		nextTypeID := curTypeID
		if req.ClearItemType {
			nextTypeID = nil
		} else if req.ItemTypeID != nil && *req.ItemTypeID != "" {
			t := *req.ItemTypeID
			nextTypeID = &t
		}
		nextStageID := curStageID
		if req.StageID != nil && *req.StageID != "" {
			st := *req.StageID
			nextStageID = &st
		}
		nextPrevStatus := prevStatus
		nextPrevStageID := prevStageID
		nextPinned := curPinned
		nextPinnedAt := curPinnedAt
		if req.IsPinned != nil {
			nextPinned = *req.IsPinned
			if nextPinned && nextPinnedAt == nil {
				nextPinnedAt = &now
			} else if !nextPinned {
				nextPinnedAt = nil
			}
		}
		nextReviewMode := dl.ReviewMode(curReviewMode)
		nextOverride := curOverride
		if req.ReviewMode != nil {
			nextReviewMode = *req.ReviewMode
			if nextReviewMode != dl.ReviewCustom {
				nextOverride = nil
			}
		}
		if req.ReviewDaysOverride != nil {
			nextOverride = req.ReviewDaysOverride
		}
		if err := dl.ValidateReviewMode(nextReviewMode, nextOverride); err != nil {
			return err
		}

		nextLastRev := curLastRev
		nextEntered := curEnteredAt
		nextCompleted := curCompletedAt
		nextArchived := curArchivedAt
		eventType := "stage_changed"
		statusChanged := nextStatus != dl.Status(curStatus)
		if statusChanged {
			eventType = "status_changed"
		} else if curPres != string(nextPres) && nextPres == dl.PresentationExpanded {
			eventType = "expanded_presentation"
		} else if req.ItemTypeID != nil && (curTypeID == nil || *curTypeID != *req.ItemTypeID) {
			eventType = "type_changed"
		}

		var defaultDays *int
		switch nextStatus {
		case dl.StatusPool:
			nextStageID = nil
			nextPrevStatus = nil
			nextPrevStageID = nil
			nextEntered = nil
			nextCompleted = nil
			nextArchived = nil
			nextPinned = false
			nextPinnedAt = nil
			if nextTypeID != nil {
				if err := tx.QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id=$1 AND space_id=$2`, *nextTypeID, spaceID).Scan(&defaultDays); err != nil {
					return errs.New(errs.ErrValidationFailed, "item_type_id not found in space")
				}
			}
		case dl.StatusActive, dl.StatusPaused, dl.StatusDone:
			tid, sid, dd, err := resolveActiveTypeAndStageTx(ctx, tx, spaceID, nextTypeID, nextStageID)
			if err != nil {
				return err
			}
			// If type changed without explicit stage_id matching the new type, land in initial stage.
			if req.ItemTypeID != nil && (curTypeID == nil || *curTypeID != tid) && (req.StageID == nil || *req.StageID == "") {
				_ = tx.QueryRow(ctx, `SELECT id FROM lifecycle_stages WHERE item_type_id = $1 AND is_initial = TRUE`, tid).Scan(&sid)
			}
			nextTypeID = &tid
			nextStageID = &sid
			defaultDays = dd
			nextPrevStatus = nil
			nextPrevStageID = nil
			nextArchived = nil
			if nextStatus == dl.StatusActive {
				if curStageID == nil || *curStageID != sid || statusChanged {
					nextEntered = &now
					nextLastRev = now
				}
				nextCompleted = nil
			} else if nextStatus == dl.StatusDone {
				if curStatus != string(dl.StatusDone) {
					nextCompleted = &now
					nextLastRev = now
				}
			}
		case dl.StatusArchived:
			if curStatus == string(dl.StatusArchived) {
				return errs.New(errs.ErrInvalidLifecycleTransition, "already archived")
			}
			ps := curStatus
			nextPrevStatus = &ps
			if curStatus == string(dl.StatusPool) {
				nextPrevStageID = nil
			} else {
				nextPrevStageID = curStageID
			}
			nextStageID = nil
			nextArchived = &now
			nextPinned = false
			nextPinnedAt = nil
		}

		_, nextDue := dl.ComputeReviewSchedule(nextStatus, nextReviewMode, nextOverride, defaultDays, nextLastRev)
		if _, err := tx.Exec(ctx, `
			UPDATE node_lifecycles
			SET status = $2, entry_presentation = $3, item_type_id = $4, stage_id = $5,
			    previous_status = $6, previous_stage_id = $7, is_pinned = $8, pinned_at = $9,
			    review_mode = $10, review_days_override = $11, last_reviewed_at = $12,
			    next_review_due_at = $13, entered_stage_at = $14, completed_at = $15, archived_at = $16,
			    lifecycle_version = lifecycle_version + 1, updated_at = NOW()
			WHERE node_id = $1
		`, nodeID, string(nextStatus), string(nextPres), nextTypeID, nextStageID,
			nextPrevStatus, nextPrevStageID, nextPinned, nextPinnedAt,
			string(nextReviewMode), nextOverride, nextLastRev,
			nextDue, nextEntered, nextCompleted, nextArchived); err != nil {
			return err
		}

		fromJSON, _ := json.Marshal(map[string]any{"status": curStatus, "item_type_id": curTypeID, "stage_id": curStageID})
		toJSON, _ := json.Marshal(map[string]any{"status": nextStatus, "item_type_id": nextTypeID, "stage_id": nextStageID})
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, from_state, to_state, reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, id.NewULID(), spaceID, nodeID, eventType, actor.Type, actor.ID, fromJSON, toJSON, strings.TrimSpace(req.Reason)); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "lifecycle.updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": nodeID, "status": nextStatus})
		}
		return nil
	})
	if err != nil {
		return NodeLifecycleDTO{}, err
	}
	return s.GetNodeLifecycle(ctx, spaceID, nodeID)
}

// ReviewCheckin explicitly refreshes last_reviewed_at and increments lifecycle_version.
func (s *Service) ReviewCheckin(ctx context.Context, spaceID, nodeID string, expectedVersion int, note string, actor workspace.Actor) (NodeLifecycleDTO, error) {
	if expectedVersion < 1 {
		return NodeLifecycleDTO{}, errs.New(errs.ErrValidationFailed, "expected_lifecycle_version must be >= 1")
	}
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var status, reviewMode string
		var typeID *string
		var override *int
		var curVer int
		var deletedAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT nl.status, nl.review_mode, nl.item_type_id, nl.review_days_override, nl.lifecycle_version, n.deleted_at
			FROM node_lifecycles nl JOIN nodes n ON n.id = nl.node_id
			WHERE nl.node_id = $1 AND nl.space_id = $2 FOR UPDATE OF nl
		`, nodeID, spaceID).Scan(&status, &reviewMode, &typeID, &override, &curVer, &deletedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotEnrolled, "node is not enrolled in lifecycle")
		}
		if err != nil {
			return err
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be reviewed")
		}
		if curVer != expectedVersion {
			return errs.WithDetails(errs.ErrLifecycleVersionConflict, "lifecycle_version mismatch", map[string]any{"current_lifecycle_version": curVer})
		}
		if status != string(dl.StatusActive) {
			return errs.New(errs.ErrInvalidLifecycleTransition, "only active lifecycle items can be reviewed")
		}
		var defaultDays *int
		if typeID != nil {
			_ = tx.QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id = $1`, *typeID).Scan(&defaultDays)
		}
		now := time.Now().UTC()
		_, nextDue := dl.ComputeReviewSchedule(dl.StatusActive, dl.ReviewMode(reviewMode), override, defaultDays, now)
		if _, err := tx.Exec(ctx, `
			UPDATE node_lifecycles
			SET last_reviewed_at = $2, next_review_due_at = $3, lifecycle_version = lifecycle_version + 1, updated_at = NOW()
			WHERE node_id = $1
		`, nodeID, now, nextDue); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, reason)
			VALUES ($1, $2, $3, 'reviewed', $4, $5, $6)
		`, id.NewULID(), spaceID, nodeID, actor.Type, actor.ID, strings.TrimSpace(note)); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "lifecycle.updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": nodeID, "reviewed": true})
		}
		return nil
	})
	if err != nil {
		return NodeLifecycleDTO{}, err
	}
	return s.GetNodeLifecycle(ctx, spaceID, nodeID)
}

// RestoreFromArchive restores an archived item either to its previous_status/stage or reactivates it.
func (s *Service) RestoreFromArchive(ctx context.Context, spaceID, nodeID string, req RestoreArchiveRequest, actor workspace.Actor) (NodeLifecycleDTO, error) {
	if req.Mode == "" {
		req.Mode = "previous"
	}
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var status, reviewMode string
		var prevStatus, prevStageID, typeID *string
		var override *int
		var curVer int
		err := tx.QueryRow(ctx, `
			SELECT status, previous_status, previous_stage_id, item_type_id, review_mode, review_days_override, lifecycle_version
			FROM node_lifecycles WHERE node_id = $1 AND space_id = $2 FOR UPDATE
		`, nodeID, spaceID).Scan(&status, &prevStatus, &prevStageID, &typeID, &reviewMode, &override, &curVer)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotEnrolled, "node is not enrolled in lifecycle")
		}
		if err != nil {
			return err
		}
		if curVer != req.ExpectedLifecycleVersion {
			return errs.New(errs.ErrLifecycleVersionConflict, "lifecycle_version mismatch")
		}
		if status != string(dl.StatusArchived) || prevStatus == nil {
			return errs.New(errs.ErrInvalidLifecycleTransition, "node is not archived")
		}
		now := time.Now().UTC()
		var targetStatus dl.Status
		var targetStage *string
		targetType := typeID
		if req.Mode == "reactivate" {
			targetStatus = dl.StatusActive
			if req.ItemTypeID != nil && *req.ItemTypeID != "" {
				targetType = req.ItemTypeID
			}
			tid, sid, dd, err := resolveActiveTypeAndStageTx(ctx, tx, spaceID, targetType, func() *string {
				if req.StageID != nil && *req.StageID != "" {
					return req.StageID
				}
				return prevStageID
			}())
			if err != nil {
				return err
			}
			targetType = &tid
			targetStage = &sid
			_, nextDue := dl.ComputeReviewSchedule(targetStatus, dl.ReviewMode(reviewMode), override, dd, now)
			if _, err := tx.Exec(ctx, `
				UPDATE node_lifecycles
				SET status = 'active', item_type_id = $2, stage_id = $3,
				    previous_status = NULL, previous_stage_id = NULL, completed_at = NULL, archived_at = NULL,
				    entered_stage_at = $4, last_reviewed_at = $4, next_review_due_at = $5,
				    lifecycle_version = lifecycle_version + 1, updated_at = NOW()
				WHERE node_id = $1
			`, nodeID, tid, sid, now, nextDue); err != nil {
				return err
			}
		} else {
			targetStatus = dl.Status(*prevStatus)
			targetStage = prevStageID
			var defaultDays *int
			if targetType != nil {
				_ = tx.QueryRow(ctx, `SELECT default_review_days FROM item_types WHERE id = $1`, *targetType).Scan(&defaultDays)
			}
			_, nextDue := dl.ComputeReviewSchedule(targetStatus, dl.ReviewMode(reviewMode), override, defaultDays, now)
			if _, err := tx.Exec(ctx, `
				UPDATE node_lifecycles
				SET status = $2, stage_id = $3,
				    previous_status = NULL, previous_stage_id = NULL, archived_at = NULL,
				    last_reviewed_at = $4, next_review_due_at = $5,
				    lifecycle_version = lifecycle_version + 1, updated_at = NOW()
				WHERE node_id = $1
			`, nodeID, string(targetStatus), targetStage, now, nextDue); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, reason)
			VALUES ($1, $2, $3, 'restored', $4, $5, $6)
		`, id.NewULID(), spaceID, nodeID, actor.Type, actor.ID, req.Mode); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return NodeLifecycleDTO{}, err
	}
	return s.GetNodeLifecycle(ctx, spaceID, nodeID)
}

// GetNodeLifecycle loads the full lifecycle projection for a single node.
func (s *Service) GetNodeLifecycle(ctx context.Context, spaceID, nodeID string) (NodeLifecycleDTO, error) {
	sp, err := loadSpaceGuard(ctx, s.txr.Pool(), spaceID, false)
	if err != nil {
		return NodeLifecycleDTO{}, err
	}
	if !sp.LifecycleOn {
		return NodeLifecycleDTO{}, errs.New(errs.ErrSpaceModuleDisabled, "lifecycle module is disabled")
	}
	var dto NodeLifecycleDTO
	var status, pres, reviewMode string
	var prevStatus *string
	var tID, tSlug, tName, tColor, tIcon *string
	var tDefaultDays, tOrder *int
	var sID, sSlug, sName, sColor *string
	var sOrder *int
	var deletedAt *time.Time
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT nl.node_id, nl.space_id, n.node_kind, n.title, n.parent_id, n.deleted_at,
		       (SELECT COUNT(*) FROM nodes c WHERE c.parent_id = n.id AND c.deleted_at IS NULL),
		       nl.status, nl.entry_presentation, nl.previous_status, nl.previous_stage_id,
		       nl.is_pinned, nl.pinned_at, nl.review_mode, nl.review_days_override,
		       nl.last_reviewed_at, nl.next_review_due_at, nl.entered_stage_at, nl.completed_at,
		       nl.archived_at, nl.lifecycle_version, nl.enrolled_at, nl.updated_at,
		       it.id, it.slug, it.name, it.color_token, it.icon, it.default_review_days, it.sort_order,
		       ls.id, ls.slug, ls.name, ls.color_token, ls.sort_order
		FROM node_lifecycles nl
		JOIN nodes n ON n.id = nl.node_id
		LEFT JOIN item_types it ON it.id = nl.item_type_id
		LEFT JOIN lifecycle_stages ls ON ls.id = nl.stage_id
		WHERE nl.node_id = $1 AND nl.space_id = $2
	`, nodeID, spaceID).Scan(
		&dto.NodeID, &dto.SpaceID, &dto.Kind, &dto.Title, &dto.ParentID, &deletedAt, &dto.ChildCount,
		&status, &pres, &prevStatus, &dto.PreviousStageID,
		&dto.IsPinned, &dto.PinnedAt, &reviewMode, &dto.ReviewDaysOverride,
		&dto.LastReviewedAt, &dto.NextReviewDueAt, &dto.EnteredStageAt, &dto.CompletedAt,
		&dto.ArchivedAt, &dto.LifecycleVersion, &dto.EnrolledAt, &dto.UpdatedAt,
		&tID, &tSlug, &tName, &tColor, &tIcon, &tDefaultDays, &tOrder,
		&sID, &sSlug, &sName, &sColor, &sOrder,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto, errs.New(errs.ErrNotEnrolled, "node is not enrolled in lifecycle")
	}
	if err != nil {
		return dto, err
	}
	dto.Status = dl.Status(status)
	dto.EntryPresentation = dl.EntryPresentation(pres)
	dto.ReviewMode = dl.ReviewMode(reviewMode)
	if prevStatus != nil {
		ps := dl.Status(*prevStatus)
		dto.PreviousStatus = &ps
	}
	if tID != nil {
		dto.ItemType = &RefSummary{ID: *tID, Slug: *tSlug, Name: *tName, ColorToken: *tColor, Icon: *tIcon, SortOrder: *tOrder}
	}
	if sID != nil {
		dto.Stage = &RefSummary{ID: *sID, Slug: *sSlug, Name: *sName, ColorToken: *sColor, SortOrder: *sOrder}
	}
	eff, _ := dl.ComputeReviewSchedule(dto.Status, dto.ReviewMode, dto.ReviewDaysOverride, tDefaultDays, dto.LastReviewedAt)
	dto.EffectiveReviewDays = eff
	dto.NeedsReview, dto.OverdueDays = dl.ComputeNeedsReview(sp.Status == space.StatusActive, deletedAt != nil, dto.Status, dto.NextReviewDueAt, time.Now().UTC())
	return dto, nil
}

// ListItems queries lifecycle items for pool/active/board/archive views with single-query child_count.
func (s *Service) ListItems(ctx context.Context, spaceID string, q ListItemsQuery) (ListItemsResponse, error) {
	info, err := requireLifecycleRead(ctx, s.txr.Pool(), spaceID)
	if err != nil {
		return ListItemsResponse{}, err
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	var resp ListItemsResponse
	resp.Items = make([]NodeLifecycleDTO, 0)

	spaceActive := info.Status == space.StatusActive
	_ = s.txr.Pool().QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE nl.status = 'pool'),
			COUNT(*) FILTER (WHERE nl.status = 'active'),
			COUNT(*) FILTER (WHERE $2 AND nl.status = 'active' AND nl.next_review_due_at IS NOT NULL AND nl.next_review_due_at <= NOW()),
			COUNT(*) FILTER (WHERE nl.status = 'paused'),
			COUNT(*) FILTER (WHERE nl.status = 'done'),
			COUNT(*) FILTER (WHERE nl.status = 'archived')
		FROM node_lifecycles nl
		JOIN nodes n ON n.id = nl.node_id
		WHERE nl.space_id = $1 AND n.deleted_at IS NULL
	`, spaceID, spaceActive).Scan(
		&resp.Counts.Pool, &resp.Counts.Active, &resp.Counts.NeedsReview,
		&resp.Counts.Paused, &resp.Counts.Done, &resp.Counts.Archived,
	)

	where := []string{"nl.space_id = $1", "n.deleted_at IS NULL"}
	args := []any{spaceID}
	argIdx := 2
	addArg := func(v any) string {
		args = append(args, v)
		p := fmt.Sprintf("$%d", argIdx)
		argIdx++
		return p
	}

	switch q.View {
	case "pool":
		where = append(where, "nl.status = 'pool'")
	case "archive":
		where = append(where, "nl.status = 'archived'")
	case "board":
		if q.IncludePaused {
			where = append(where, "nl.status IN ('active','paused','done')")
		} else {
			where = append(where, "nl.status IN ('active','done')")
		}
	case "active", "":
		switch q.SubFilter {
		case "needs_review":
			if !spaceActive {
				return resp, nil
			}
			where = append(where, "nl.status = 'active' AND nl.next_review_due_at IS NOT NULL AND nl.next_review_due_at <= NOW()")
		case "paused":
			where = append(where, "nl.status = 'paused'")
		case "done":
			where = append(where, "nl.status = 'done'")
		default:
			where = append(where, "nl.status = 'active'")
		}
	}
	if q.ItemTypeID != "" {
		where = append(where, "nl.item_type_id = "+addArg(q.ItemTypeID))
	}
	if q.StageID != "" {
		where = append(where, "nl.stage_id = "+addArg(q.StageID))
	}
	if q.IsPinned != nil {
		where = append(where, "nl.is_pinned = "+addArg(*q.IsPinned))
	}
	if q.NeedsReview != nil && *q.NeedsReview {
		if !spaceActive {
			return resp, nil
		}
		where = append(where, "nl.status = 'active' AND nl.next_review_due_at IS NOT NULL AND nl.next_review_due_at <= NOW()")
	}
	if strings.TrimSpace(q.Query) != "" {
		where = append(where, "n.title ILIKE "+addArg("%"+strings.TrimSpace(q.Query)+"%"))
	}

	orderBy := "nl.is_pinned DESC, nl.pinned_at DESC NULLS LAST, nl.next_review_due_at ASC NULLS LAST, nl.last_reviewed_at ASC"
	switch {
	case q.View == "pool" && q.Sort == "oldest":
		orderBy = "nl.enrolled_at ASC"
	case q.View == "pool":
		orderBy = "nl.enrolled_at DESC"
	case q.View == "archive":
		orderBy = "nl.archived_at DESC"
	case q.Sort == "updated":
		orderBy = "nl.is_pinned DESC, n.updated_at DESC"
	case q.Sort == "enrolled":
		orderBy = "nl.is_pinned DESC, nl.enrolled_at DESC"
	case q.Sort == "type_stage":
		orderBy = "nl.is_pinned DESC, it.sort_order ASC NULLS LAST, ls.sort_order ASC NULLS LAST, nl.last_reviewed_at ASC"
	}

	limitP := addArg(q.Limit)
	offsetP := addArg(q.Offset)
	querySQL := `
		WITH child_counts AS (
			SELECT parent_id, COUNT(*)::int AS cnt FROM nodes
			WHERE space_id = $1 AND deleted_at IS NULL AND parent_id IS NOT NULL
			GROUP BY parent_id
		)
		SELECT nl.node_id, nl.space_id, n.node_kind, n.title, n.parent_id, COALESCE(cc.cnt, 0),
		       nl.status, nl.entry_presentation, nl.previous_status, nl.previous_stage_id,
		       nl.is_pinned, nl.pinned_at, nl.review_mode, nl.review_days_override,
		       nl.last_reviewed_at, nl.next_review_due_at, nl.entered_stage_at, nl.completed_at,
		       nl.archived_at, nl.lifecycle_version, nl.enrolled_at, nl.updated_at,
		       it.id, it.slug, it.name, it.color_token, it.icon, it.default_review_days, it.sort_order,
		       ls.id, ls.slug, ls.name, ls.color_token, ls.sort_order
		FROM node_lifecycles nl
		JOIN nodes n ON n.id = nl.node_id
		LEFT JOIN child_counts cc ON cc.parent_id = nl.node_id
		LEFT JOIN item_types it ON it.id = nl.item_type_id
		LEFT JOIN lifecycle_stages ls ON ls.id = nl.stage_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + orderBy + `
		LIMIT ` + limitP + ` OFFSET ` + offsetP

	rows, err := s.txr.Pool().Query(ctx, querySQL, args...)
	if err != nil {
		return ListItemsResponse{}, err
	}
	defer rows.Close()
	now := time.Now().UTC()
	for rows.Next() {
		var dto NodeLifecycleDTO
		var status, pres, reviewMode string
		var prevStatus *string
		var tID, tSlug, tName, tColor, tIcon *string
		var tDefaultDays, tOrder *int
		var sID, sSlug, sName, sColor *string
		var sOrder *int
		if err := rows.Scan(
			&dto.NodeID, &dto.SpaceID, &dto.Kind, &dto.Title, &dto.ParentID, &dto.ChildCount,
			&status, &pres, &prevStatus, &dto.PreviousStageID,
			&dto.IsPinned, &dto.PinnedAt, &reviewMode, &dto.ReviewDaysOverride,
			&dto.LastReviewedAt, &dto.NextReviewDueAt, &dto.EnteredStageAt, &dto.CompletedAt,
			&dto.ArchivedAt, &dto.LifecycleVersion, &dto.EnrolledAt, &dto.UpdatedAt,
			&tID, &tSlug, &tName, &tColor, &tIcon, &tDefaultDays, &tOrder,
			&sID, &sSlug, &sName, &sColor, &sOrder,
		); err != nil {
			return ListItemsResponse{}, err
		}
		dto.Status = dl.Status(status)
		dto.EntryPresentation = dl.EntryPresentation(pres)
		dto.ReviewMode = dl.ReviewMode(reviewMode)
		if prevStatus != nil {
			ps := dl.Status(*prevStatus)
			dto.PreviousStatus = &ps
		}
		if tID != nil {
			dto.ItemType = &RefSummary{ID: *tID, Slug: *tSlug, Name: *tName, ColorToken: *tColor, Icon: *tIcon, SortOrder: *tOrder}
		}
		if sID != nil {
			dto.Stage = &RefSummary{ID: *sID, Slug: *sSlug, Name: *sName, ColorToken: *sColor, SortOrder: *sOrder}
		}
		eff, _ := dl.ComputeReviewSchedule(dto.Status, dto.ReviewMode, dto.ReviewDaysOverride, tDefaultDays, dto.LastReviewedAt)
		dto.EffectiveReviewDays = eff
		dto.NeedsReview, dto.OverdueDays = dl.ComputeNeedsReview(spaceActive, false, dto.Status, dto.NextReviewDueAt, now)
		resp.Items = append(resp.Items, dto)
	}
	resp.Total = len(resp.Items)
	return resp, rows.Err()
}

// BatchArchiveDone archives up to 500 done items atomically and stores a 24h undo snapshot.
func (s *Service) BatchArchiveDone(ctx context.Context, spaceID string, req BatchArchiveDoneRequest, actor workspace.Actor) (string, int, time.Time, error) {
	if len(req.NodeIDs) > MaxBatchItems {
		return "", 0, time.Time{}, errs.New(errs.ErrBatchLimitExceeded, "batch limit is 500 items")
	}
	batchID := id.NewULID()
	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	archivedCount := 0

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		// Idempotency check if key provided
		if req.IdempotencyKey != "" {
			var existingID string
			var existingCnt int
			var existingExp time.Time
			err := tx.QueryRow(ctx, `
				SELECT id, affected_count, expires_at FROM lifecycle_batches
				WHERE space_id = $1 AND batch_type = 'batch_archive_done' AND idempotency_key = $2
			`, spaceID, req.IdempotencyKey).Scan(&existingID, &existingCnt, &existingExp)
			if err == nil {
				batchID, archivedCount, expiresAt = existingID, existingCnt, existingExp
				return nil
			}
		}

		query := `
			SELECT nl.node_id FROM node_lifecycles nl
			JOIN nodes n ON n.id = nl.node_id
			WHERE nl.space_id = $1 AND nl.status = 'done' AND n.deleted_at IS NULL
		`
		args := []any{spaceID}
		if req.ItemTypeID != nil && *req.ItemTypeID != "" {
			args = append(args, *req.ItemTypeID)
			query += fmt.Sprintf(" AND nl.item_type_id = $%d", len(args))
		}
		if len(req.NodeIDs) > 0 {
			args = append(args, req.NodeIDs)
			query += fmt.Sprintf(" AND nl.node_id = ANY($%d)", len(args))
		}
		query += " ORDER BY nl.completed_at ASC NULLS FIRST LIMIT 500 FOR UPDATE OF nl"

		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		ids := make([]string, 0)
		for rows.Next() {
			var nid string
			if err := rows.Scan(&nid); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, nid)
		}
		rows.Close()

		type snapEntry struct {
			NodeID                   string `json:"node_id"`
			PostBatchLifecycleVersion int   `json:"post_batch_lifecycle_version"`
		}
		snaps := make([]snapEntry, 0, len(ids))
		if len(ids) > 0 {
			uRows, err := tx.Query(ctx, `
				UPDATE node_lifecycles
				SET previous_status = 'done', previous_stage_id = stage_id, stage_id = NULL,
				    status = 'archived', archived_at = NOW(), is_pinned = FALSE, pinned_at = NULL,
				    next_review_due_at = NULL, lifecycle_version = lifecycle_version + 1, updated_at = NOW()
				WHERE node_id = ANY($1)
				RETURNING node_id, lifecycle_version
			`, ids)
			if err != nil {
				return err
			}
			for uRows.Next() {
				var e snapEntry
				if err := uRows.Scan(&e.NodeID, &e.PostBatchLifecycleVersion); err != nil {
					uRows.Close()
					return err
				}
				snaps = append(snaps, e)
			}
			uRows.Close()
		}
		archivedCount = len(snaps)
		snapJSON, _ := json.Marshal(snaps)
		var idemPtr *string
		if req.IdempotencyKey != "" {
			k := req.IdempotencyKey
			idemPtr = &k
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_batches (id, space_id, batch_type, actor_type, actor_id, idempotency_key, affected_count, items_snapshot, expires_at)
			VALUES ($1, $2, 'batch_archive_done', 'owner', $3, $4, $5, $6, $7)
		`, batchID, spaceID, actor.ID, idemPtr, archivedCount, snapJSON, expiresAt); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, batch_id, event_type, actor_type, actor_id, reason)
			VALUES ($1, $2, NULL, $3, 'batch_archived', 'owner', $4, 'batch archive done')
		`, id.NewULID(), spaceID, batchID, actor.ID)
		return err
	})
	return batchID, archivedCount, expiresAt, err
}

// UndoBatch safely reverses a batch_archive_done within 24h without replaying stale stage_id snapshots.
func (s *Service) UndoBatch(ctx context.Context, spaceID, batchID string, actor workspace.Actor) (int, []SkippedItem, error) {
	restored := 0
	skipped := make([]SkippedItem, 0)
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		var snapRaw []byte
		var expiresAt time.Time
		var undoneAt *time.Time
		var bType string
		err := tx.QueryRow(ctx, `
			SELECT batch_type, items_snapshot, expires_at, undone_at
			FROM lifecycle_batches WHERE id = $1 AND space_id = $2 FOR UPDATE
		`, batchID, spaceID).Scan(&bType, &snapRaw, &expiresAt, &undoneAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "batch not found")
		}
		if err != nil {
			return err
		}
		if bType != "batch_archive_done" {
			return errs.New(errs.ErrValidationFailed, "only batch_archive_done supports undo")
		}
		if undoneAt != nil || time.Now().UTC().After(expiresAt) {
			return errs.New(errs.ErrBatchUndoExpired, "batch undo window expired or already undone")
		}
		var snaps []struct {
			NodeID                    string `json:"node_id"`
			PostBatchLifecycleVersion int    `json:"post_batch_lifecycle_version"`
		}
		_ = json.Unmarshal(snapRaw, &snaps)
		for _, item := range snaps {
			tag, err := tx.Exec(ctx, `
				UPDATE node_lifecycles nl
				SET status = 'done', stage_id = nl.previous_stage_id,
				    previous_status = NULL, previous_stage_id = NULL, archived_at = NULL,
				    lifecycle_version = nl.lifecycle_version + 1, updated_at = NOW()
				FROM nodes n
				WHERE nl.node_id = $1 AND n.id = nl.node_id
				  AND n.deleted_at IS NULL AND nl.space_id = $2
				  AND nl.status = 'archived' AND nl.previous_status = 'done'
				  AND nl.lifecycle_version = $3
			`, item.NodeID, spaceID, item.PostBatchLifecycleVersion)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				restored++
			} else {
				skipped = append(skipped, SkippedItem{NodeID: item.NodeID, Reason: "version_changed_or_migrated"})
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE lifecycle_batches SET undone_at = NOW() WHERE id = $1`, batchID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, batch_id, event_type, actor_type, actor_id, reason)
			VALUES ($1, $2, NULL, $3, 'batch_undone', 'owner', $4, 'batch archive undone')
		`, id.NewULID(), spaceID, batchID, actor.ID)
		return err
	})
	return restored, skipped, err
}

// BatchTriage performs batch activate/archive/detach on pool items (<= 500 items).
func (s *Service) BatchTriage(ctx context.Context, spaceID string, req BatchTriageRequest, actor workspace.Actor) (int, []SkippedItem, error) {
	if len(req.NodeIDs) == 0 || len(req.NodeIDs) > MaxBatchItems {
		return 0, nil, errs.New(errs.ErrBatchLimitExceeded, "node_ids must contain 1..500 items")
	}
	affected := 0
	skipped := make([]SkippedItem, 0)
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireLifecycleWrite(ctx, tx, spaceID); err != nil {
			return err
		}
		switch req.Action {
		case "activate":
			tid, sid, dd, err := resolveActiveTypeAndStageTx(ctx, tx, spaceID, req.ItemTypeID, req.StageID)
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			_, nextDue := dl.ComputeReviewSchedule(dl.StatusActive, dl.ReviewInherit, nil, dd, now)
			tag, err := tx.Exec(ctx, `
				UPDATE node_lifecycles nl
				SET status = 'active', item_type_id = $3, stage_id = $4,
				    entered_stage_at = $5, last_reviewed_at = $5,
				    next_review_due_at = CASE WHEN nl.review_mode = 'disabled' THEN NULL ELSE $6 END,
				    lifecycle_version = nl.lifecycle_version + 1, updated_at = NOW()
				FROM nodes n
				WHERE nl.node_id = ANY($2) AND n.id = nl.node_id
				  AND nl.space_id = $1 AND n.deleted_at IS NULL AND nl.status = 'pool'
			`, spaceID, req.NodeIDs, tid, sid, now, nextDue)
			if err != nil {
				return err
			}
			affected = int(tag.RowsAffected())
		case "archive":
			tag, err := tx.Exec(ctx, `
				UPDATE node_lifecycles nl
				SET previous_status = 'pool', previous_stage_id = NULL, stage_id = NULL,
				    status = 'archived', archived_at = NOW(), is_pinned = FALSE, pinned_at = NULL,
				    next_review_due_at = NULL, lifecycle_version = nl.lifecycle_version + 1, updated_at = NOW()
				FROM nodes n
				WHERE nl.node_id = ANY($2) AND n.id = nl.node_id
				  AND nl.space_id = $1 AND n.deleted_at IS NULL AND nl.status = 'pool'
			`, spaceID, req.NodeIDs)
			if err != nil {
				return err
			}
			affected = int(tag.RowsAffected())
		case "detach":
			tag, err := tx.Exec(ctx, `DELETE FROM node_lifecycles WHERE space_id = $1 AND node_id = ANY($2)`, spaceID, req.NodeIDs)
			if err != nil {
				return err
			}
			affected = int(tag.RowsAffected())
		default:
			return errs.New(errs.ErrValidationFailed, "action must be activate, archive, or detach")
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO lifecycle_batches (id, space_id, batch_type, actor_type, actor_id, affected_count, expires_at)
			VALUES ($1, $2, 'batch_triage', 'owner', $3, $4, NOW() + INTERVAL '24 hours')
		`, id.NewULID(), spaceID, actor.ID, affected)
		return err
	})
	return affected, skipped, err
}

// ListNodeEvents returns chronological lifecycle audit events for a node.
func (s *Service) ListNodeEvents(ctx context.Context, spaceID, nodeID string) ([]LifecycleEventDTO, error) {
	if _, err := requireLifecycleRead(ctx, s.txr.Pool(), spaceID); err != nil {
		return nil, err
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, node_id, batch_id, event_type, actor_type, actor_id, reason, created_at
		FROM lifecycle_events WHERE space_id = $1 AND node_id = $2 ORDER BY created_at DESC LIMIT 100
	`, spaceID, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LifecycleEventDTO, 0)
	for rows.Next() {
		var e LifecycleEventDTO
		if err := rows.Scan(&e.ID, &e.SpaceID, &e.NodeID, &e.BatchID, &e.EventType, &e.ActorType, &e.ActorID, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- Workspace hook methods (called atomically from workspace services via CompositeHooks) ---

// OnNodeCreatedPromoteParentTx upgrades a parent card node to expanded when its first child is created.
func (s *Service) OnNodeCreatedPromoteParentTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor workspace.Actor) error {
	if parentID == nil || *parentID == "" {
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE node_lifecycles
		SET entry_presentation = 'expanded', lifecycle_version = lifecycle_version + 1, updated_at = NOW()
		WHERE node_id = $1 AND space_id = $2 AND entry_presentation = 'card'
	`, *parentID, spaceID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, reason)
		VALUES ($1, $2, $3, 'expanded_presentation', $4, $5, 'promoted on first child creation')
	`, id.NewULID(), spaceID, *parentID, actor.Type, actor.ID)
	return err
}

// OnNodeContentSavedSilentRefreshTx refreshes last_reviewed_at on substantial saves without incrementing lifecycle_version!
func (s *Service) OnNodeContentSavedSilentRefreshTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, contentHashChanged bool) error {
	if !contentHashChanged {
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE node_lifecycles nl
		SET last_reviewed_at = NOW(),
		    next_review_due_at = CASE
		        WHEN nl.review_mode = 'disabled' THEN NULL
		        WHEN nl.review_mode = 'custom' AND nl.review_days_override IS NOT NULL THEN NOW() + (nl.review_days_override * INTERVAL '1 day')
		        WHEN nl.review_mode = 'inherit' THEN (
		            SELECT CASE WHEN it.default_review_days IS NOT NULL THEN NOW() + (it.default_review_days * INTERVAL '1 day') ELSE NULL END
		            FROM item_types it WHERE it.space_id = nl.space_id AND it.id = nl.item_type_id
		        )
		        ELSE NULL
		    END,
		    updated_at = NOW()
		FROM spaces sp
		WHERE nl.node_id = $1 AND nl.space_id = $2 AND sp.id = $2
		  AND sp.status = 'active' AND nl.status = 'active'
		  AND (
		      (nl.next_review_due_at IS NOT NULL AND nl.next_review_due_at <= NOW())
		      OR nl.last_reviewed_at <= NOW() - INTERVAL '5 minutes'
		  )
	`, nodeID, spaceID)
	return err
}

// PreflightMoveSubtree counts active subtree lifecycle rows prior to cross-space MoveNode.
func (s *Service) PreflightMoveSubtree(ctx context.Context, srcSpaceID string, nodeIDs []string) (workspace.MoveSubtreeLifecycleInfo, error) {
	if len(nodeIDs) == 0 {
		return workspace.MoveSubtreeLifecycleInfo{}, nil
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT status, item_type_id FROM node_lifecycles
		WHERE space_id = $1 AND node_id = ANY($2)
	`, srcSpaceID, nodeIDs)
	if err != nil {
		return workspace.MoveSubtreeLifecycleInfo{}, err
	}
	defer rows.Close()
	info := workspace.MoveSubtreeLifecycleInfo{StatusCounts: map[string]int{}}
	seenTypes := map[string]bool{}
	for rows.Next() {
		var st string
		var tid *string
		if err := rows.Scan(&st, &tid); err != nil {
			return info, err
		}
		info.Count++
		info.StatusCounts[st]++
		if tid != nil && !seenTypes[*tid] {
			seenTypes[*tid] = true
			info.SourceTypeIDs = append(info.SourceTypeIDs, *tid)
		}
	}
	return info, rows.Err()
}

// OnNodeMovedTx migrates active subtree NodeLifecycle records atomically inside MoveNode tx.
func (s *Service) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt workspace.NodeMovedEvent) error {
	var lcCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM node_lifecycles WHERE space_id = $1 AND node_id = ANY($2)`, evt.SourceSpaceID, evt.NodeIDs).Scan(&lcCount); err != nil {
		return err
	}
	if lcCount == 0 {
		return nil
	}
	if evt.LifecycleMigration == nil || evt.LifecycleMigration.Strategy == "" {
		return errs.WithDetails(errs.ErrLifecycleMigrationRequired, "active subtree contains lifecycle items; provide lifecycle_migration strategy", map[string]any{
			"lifecycle_node_count": lcCount,
		})
	}
	switch evt.LifecycleMigration.Strategy {
	case "detach_lifecycle":
		_, err := tx.Exec(ctx, `DELETE FROM node_lifecycles WHERE space_id = $1 AND node_id = ANY($2)`, evt.SourceSpaceID, evt.NodeIDs)
		return err
	case "demote_to_pool":
		dstInfo, err := loadSpaceGuard(ctx, tx, evt.TargetSpaceID, false)
		if err != nil {
			return err
		}
		if !dstInfo.LifecycleOn {
			return errs.New(errs.ErrSpaceModuleDisabled, "target space has lifecycle disabled; only detach_lifecycle allowed")
		}
		_, err = tx.Exec(ctx, `
			UPDATE node_lifecycles
			SET space_id = $3, status = 'pool', item_type_id = NULL, stage_id = NULL,
			    previous_status = NULL, previous_stage_id = NULL,
			    archived_at = NULL, completed_at = NULL, is_pinned = FALSE, pinned_at = NULL,
			    next_review_due_at = NULL, lifecycle_version = lifecycle_version + 1, updated_at = NOW()
			WHERE space_id = $1 AND node_id = ANY($2)
		`, evt.SourceSpaceID, evt.NodeIDs, evt.TargetSpaceID)
		return err
	case "map_to_target":
		dstInfo, err := loadSpaceGuard(ctx, tx, evt.TargetSpaceID, false)
		if err != nil {
			return err
		}
		if !dstInfo.LifecycleOn {
			return errs.New(errs.ErrSpaceModuleDisabled, "target space has lifecycle disabled; only detach_lifecycle allowed")
		}
		var tgtTypeID, tgtStageID *string
		if evt.LifecycleMigration.TargetItemTypeID != "" {
			t := evt.LifecycleMigration.TargetItemTypeID
			tgtTypeID = &t
		}
		if evt.LifecycleMigration.TargetStageID != "" {
			st := evt.LifecycleMigration.TargetStageID
			tgtStageID = &st
		}
		tid, sid, dd, err := resolveActiveTypeAndStageTx(ctx, tx, evt.TargetSpaceID, tgtTypeID, tgtStageID)
		if err != nil {
			return err
		}
		// Update active/paused/done, archived (with prev stage), and pool cleanly satisfying INV-LC-01..03.
		if _, err := tx.Exec(ctx, `
			UPDATE node_lifecycles
			SET space_id = $3,
			    item_type_id = CASE WHEN status = 'pool' AND item_type_id IS NULL THEN NULL
			                        WHEN status = 'archived' AND previous_status = 'pool' AND item_type_id IS NULL THEN NULL
			                        ELSE $4 END,
			    stage_id = CASE WHEN status IN ('active','paused','done') THEN $5 ELSE NULL END,
			    previous_stage_id = CASE WHEN status = 'archived' AND previous_status IN ('active','paused','done') THEN $5 ELSE NULL END,
			    next_review_due_at = CASE
			        WHEN status = 'active' AND review_mode = 'inherit' AND $6::int IS NOT NULL THEN last_reviewed_at + ($6::int * INTERVAL '1 day')
			        WHEN status = 'active' AND review_mode = 'inherit' AND $6::int IS NULL THEN NULL
			        ELSE next_review_due_at END,
			    lifecycle_version = lifecycle_version + 1, updated_at = NOW()
			WHERE space_id = $1 AND node_id = ANY($2)
		`, evt.SourceSpaceID, evt.NodeIDs, evt.TargetSpaceID, tid, sid, dd); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO lifecycle_events (id, space_id, node_id, event_type, actor_type, actor_id, reason)
			VALUES ($1, $2, NULL, 'cross_space_migrated', $3, $4, 'cross-space subtree migration')
		`, id.NewULID(), evt.TargetSpaceID, evt.Actor.Type, evt.Actor.ID)
		return err
	default:
		return errs.New(errs.ErrValidationFailed, "invalid lifecycle_migration.strategy")
	}
}

// EnrichTreeNodes attaches minimal LifecycleBadge only when space has lifecycle enabled.
func (s *Service) EnrichTreeNodes(ctx context.Context, spaceID string, lifecycleEnabled bool, items []workspace.TreeNodeSummary) error {
	if !lifecycleEnabled || len(items) == 0 {
		return nil
	}
	nodeIDs := make([]string, len(items))
	idxMap := make(map[string]int, len(items))
	for i, it := range items {
		nodeIDs[i] = it.ID
		idxMap[it.ID] = i
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT nl.node_id, nl.status, nl.entry_presentation, nl.next_review_due_at,
		       it.name, it.color_token, ls.name
		FROM node_lifecycles nl
		LEFT JOIN item_types it ON it.id = nl.item_type_id
		LEFT JOIN lifecycle_stages ls ON ls.id = nl.stage_id
		WHERE nl.space_id = $1 AND nl.node_id = ANY($2)
	`, spaceID, nodeIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	now := time.Now().UTC()
	for rows.Next() {
		var nid, st, pres string
		var due *time.Time
		var tName, tColor, sName *string
		if err := rows.Scan(&nid, &st, &pres, &due, &tName, &tColor, &sName); err != nil {
			return err
		}
		if idx, ok := idxMap[nid]; ok {
			color := "accent-slate"
			if tColor != nil && *tColor != "" {
				color = *tColor
			}
			tn, sn := "", ""
			if tName != nil {
				tn = *tName
			}
			if sName != nil {
				sn = *sName
			}
			needs, _ := dl.ComputeNeedsReview(true, false, dl.Status(st), due, now)
			items[idx].LifecycleBadge = &TreeBadge{
				Status:            dl.Status(st),
				EntryPresentation: dl.EntryPresentation(pres),
				TypeName:          tn,
				StageName:         sn,
				ColorToken:        color,
				NeedsReview:       needs,
			}
		}
	}
	return rows.Err()
}

// EnrichNodeDetail attaches full NodeLifecycleDTO when enrolled and space has lifecycle enabled.
func (s *Service) EnrichNodeDetail(ctx context.Context, detail *workspace.NodeDetail) error {
	if detail == nil {
		return nil
	}
	lc, err := s.GetNodeLifecycle(ctx, detail.SpaceID, detail.ID)
	if err == nil {
		detail.Lifecycle = lc
	}
	return nil
}

func (s *Service) resolveActiveTypeAndStage(ctx context.Context, spaceID string, typeID, stageID *string) (string, string, *int, error) {
	var tid, sid string
	var dd *int
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		tid, sid, dd, e = resolveActiveTypeAndStageTx(ctx, tx, spaceID, typeID, stageID)
		return e
	})
	return tid, sid, dd, err
}

func resolveActiveTypeAndStageTx(ctx context.Context, tx pgx.Tx, spaceID string, typeID, stageID *string) (string, string, *int, error) {
	var tid string
	var defaultDays *int
	if typeID != nil && *typeID != "" {
		err := tx.QueryRow(ctx, `SELECT id, default_review_days FROM item_types WHERE id = $1 AND space_id = $2`, *typeID, spaceID).Scan(&tid, &defaultDays)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil, errs.New(errs.ErrValidationFailed, "item_type_id not found in space")
		}
		if err != nil {
			return "", "", nil, err
		}
	} else {
		err := tx.QueryRow(ctx, `SELECT id, default_review_days FROM item_types WHERE space_id = $1 AND is_default = TRUE`, spaceID).Scan(&tid, &defaultDays)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil, errs.New(errs.ErrNoItemTypeConfigured, "no item type configured in this space")
		}
		if err != nil {
			return "", "", nil, err
		}
	}
	var sid string
	if stageID != nil && *stageID != "" {
		err := tx.QueryRow(ctx, `SELECT id FROM lifecycle_stages WHERE id = $1 AND space_id = $2 AND item_type_id = $3`, *stageID, spaceID, tid).Scan(&sid)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil, errs.New(errs.ErrInvalidLifecycleTransition, "stage_id does not belong to item_type_id")
		}
		if err != nil {
			return "", "", nil, err
		}
	} else {
		err := tx.QueryRow(ctx, `SELECT id FROM lifecycle_stages WHERE item_type_id = $1 AND is_initial = TRUE`, tid).Scan(&sid)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil, errs.New(errs.ErrNoItemTypeConfigured, "item type has no initial stage")
		}
		if err != nil {
			return "", "", nil, err
		}
	}
	return tid, sid, defaultDays, nil
}
