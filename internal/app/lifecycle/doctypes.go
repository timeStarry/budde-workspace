package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
)

func decodeCustomFields(raw []byte) []dl.CustomFieldDef {
	if len(raw) == 0 || string(raw) == "null" {
		return []dl.CustomFieldDef{}
	}
	var out []dl.CustomFieldDef
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []dl.CustomFieldDef{}
	}
	return out
}

func requireSpaceWritable(ctx context.Context, tx pgx.Tx, spaceID string) (spaceGuardInfo, error) {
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
	return info, nil
}

// ListDocTypes returns all configured document/item types for a space regardless of whether
// the optional Kanban workflow module is toggled on.
func (s *Service) ListDocTypes(ctx context.Context, spaceID string) (ConfigResponse, error) {
	info, err := loadSpaceGuard(ctx, s.txr.Pool(), spaceID, false)
	if err != nil {
		return ConfigResponse{}, err
	}
	if info.Status == space.StatusTrashed {
		return ConfigResponse{}, errs.New(errs.ErrNotFound, "space not found")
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
		LifecycleEnabled: info.LifecycleOn,
		ConfigVersion:    info.ConfigVersion,
		ItemTypes:        types,
	}, sRows.Err()
}

// CreateDocType creates a space-scoped document type (auto-seeding neutral stages if omitted),
// working whether or not the Kanban lifecycle view is enabled.
func (s *Service) CreateDocType(ctx context.Context, spaceID string, req CreateTypeRequest) (ItemTypeDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 32 {
		return ItemTypeDTO{}, errs.New(errs.ErrValidationFailed, "type name must be 1..32 characters")
	}
	if err := dl.ValidateSlug(req.Slug); err != nil {
		return ItemTypeDTO{}, err
	}
	if req.ColorToken == "" {
		req.ColorToken = "accent-blue"
	}
	if err := dl.ValidateColorToken(req.ColorToken); err != nil {
		return ItemTypeDTO{}, err
	}
	if req.Icon == "" {
		req.Icon = "file-text"
	}
	if err := dl.ValidateIcon(req.Icon); err != nil {
		return ItemTypeDTO{}, err
	}
	if err := dl.ValidateDefaultReviewDays(req.DefaultReviewDays); err != nil {
		return ItemTypeDTO{}, err
	}
	cf, err := dl.ValidateCustomFields(req.CustomFields)
	if err != nil {
		return ItemTypeDTO{}, err
	}
	stages := req.Stages
	if len(stages) == 0 {
		stages = []CreateStageRequest{
			{Name: "待处理", Slug: "intake", ColorToken: "accent-slate", SortOrder: 10, IsInitial: true},
			{Name: "推进中", Slug: "progress", ColorToken: req.ColorToken, SortOrder: 20, IsInitial: false},
			{Name: "完成", Slug: "done", ColorToken: "accent-green", SortOrder: 30, IsInitial: false},
		}
	}
	if len(stages) > 12 {
		return ItemTypeDTO{}, errs.New(errs.ErrValidationFailed, "item type cannot exceed 12 stages")
	}
	wfEnabled := false
	if req.WorkflowEnabled != nil {
		wfEnabled = *req.WorkflowEnabled
	}

	var out ItemTypeDTO
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireSpaceWritable(ctx, tx, spaceID); err != nil {
			return err
		}
		var cnt int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM item_types WHERE space_id = $1`, spaceID).Scan(&cnt)
		if cnt >= 20 {
			return errs.New(errs.ErrValidationFailed, "space cannot exceed 20 document types")
		}
		isDefault := req.IsDefault || cnt == 0
		if isDefault {
			if _, err := tx.Exec(ctx, `UPDATE item_types SET is_default = FALSE WHERE space_id = $1 AND is_default = TRUE`, spaceID); err != nil {
				return err
			}
		}
		var maxSort int
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), 0) FROM item_types WHERE space_id = $1`, spaceID).Scan(&maxSort)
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
			Stages:            make([]StageDTO, 0, len(stages)),
		}
		hasInit := false
		for _, st := range stages {
			if st.IsInitial {
				hasInit = true
				break
			}
		}
		for i, st := range stages {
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

// UpdateDocType updates a document type's metadata, custom_fields, and workflow_enabled toggle
// even when the Kanban lifecycle view is off.
func (s *Service) UpdateDocType(ctx context.Context, spaceID, typeID string, req UpdateTypeRequest) (ItemTypeDTO, error) {
	var out ItemTypeDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireSpaceWritable(ctx, tx, spaceID); err != nil {
			return err
		}
		var cfRaw []byte
		err := tx.QueryRow(ctx, `
			SELECT id, space_id, slug, name, color_token, icon, default_review_days, sort_order, is_default,
			       workflow_enabled, custom_fields
			FROM item_types WHERE id = $1 AND space_id = $2 FOR UPDATE
		`, typeID, spaceID).Scan(&out.ID, &out.SpaceID, &out.Slug, &out.Name, &out.ColorToken, &out.Icon, &out.DefaultReviewDays, &out.SortOrder, &out.IsDefault, &out.WorkflowEnabled, &cfRaw)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "document type not found")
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
		if req.ClearReviewDays {
			out.DefaultReviewDays = nil
		} else if req.DefaultReviewDays != nil {
			if err := dl.ValidateDefaultReviewDays(req.DefaultReviewDays); err != nil {
				return err
			}
			out.DefaultReviewDays = req.DefaultReviewDays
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
		_, err = tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
	return out, err
}

// DeleteDocType deletes a document type when no active lifecycle rows reference it (clears nodes.item_type_id via ON DELETE SET NULL).
func (s *Service) DeleteDocType(ctx context.Context, spaceID, typeID string) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if _, err := requireSpaceWritable(ctx, tx, spaceID); err != nil {
			return err
		}
		var lcCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM node_lifecycles WHERE space_id = $1 AND item_type_id = $2`, spaceID, typeID).Scan(&lcCount); err != nil {
			return err
		}
		if lcCount > 0 {
			return errs.New(errs.ErrPolicyVersionConflict, "document type is referenced by active lifecycle items; use lifecycle delete migration")
		}
		tag, err := tx.Exec(ctx, `DELETE FROM item_types WHERE id = $1 AND space_id = $2`, typeID, spaceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errs.New(errs.ErrNotFound, "document type not found")
		}
		_, err = tx.Exec(ctx, `UPDATE spaces SET lifecycle_config_version = lifecycle_config_version + 1, updated_at = NOW() WHERE id = $1`, spaceID)
		return err
	})
}
