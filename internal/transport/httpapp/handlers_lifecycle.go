package httpapp

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
)

// requireOwnerCookie restricts control-plane endpoints (lifecycle config/batch, MCP tokens/audit)
// strictly to authenticated browser cookie sessions (rejects Bearer CLI sessions).
func (s *Server) requireOwnerCookie(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		via, _ := r.Context().Value(ctxAuthVia).(string)
		if via != "cookie" {
			writeErrorCode(w, r, errs.ErrTokenScopeDenied, "control-plane endpoint requires owner browser cookie session")
			return
		}
		next(w, r)
	})
}

func (s *Server) handleGetLifecycleConfig(w http.ResponseWriter, r *http.Request) {
	if s.lifecycle == nil {
		writeErrorCode(w, r, errs.ErrSpaceModuleDisabled, "lifecycle service not enabled")
		return
	}
	res, err := s.lifecycle.GetConfig(r.Context(), r.PathValue("space_id"), true)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCreateItemType(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.CreateTypeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.CreateItemType(r.Context(), r.PathValue("space_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func decodeUpdateTypeRequest(r *http.Request) (lifecycle.UpdateTypeRequest, error) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r, &raw); err != nil {
		return lifecycle.UpdateTypeRequest{}, err
	}
	var req lifecycle.UpdateTypeRequest
	if b, err := json.Marshal(raw); err == nil {
		if err := json.Unmarshal(b, &req); err != nil {
			return req, errs.New(errs.ErrValidationFailed, "invalid update type payload")
		}
	}
	if _, ok := raw["custom_fields"]; ok {
		req.CustomFieldsSet = true
		if string(raw["custom_fields"]) != "null" {
			var fields []dl.CustomFieldDef
			if err := json.Unmarshal(raw["custom_fields"], &fields); err != nil {
				return req, errs.New(errs.ErrValidationFailed, "invalid custom_fields payload")
			}
			req.CustomFields = fields
		}
	}
	return req, nil
}

func (s *Server) handleUpdateItemType(w http.ResponseWriter, r *http.Request) {
	req, err := decodeUpdateTypeRequest(r)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.UpdateItemType(r.Context(), r.PathValue("space_id"), r.PathValue("type_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListDocTypes(w http.ResponseWriter, r *http.Request) {
	if s.lifecycle == nil {
		writeJSON(w, http.StatusOK, map[string]any{"item_types": []any{}})
		return
	}
	res, err := s.lifecycle.ListDocTypes(r.Context(), r.PathValue("space_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCreateDocType(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.CreateTypeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.CreateDocType(r.Context(), r.PathValue("space_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleUpdateDocType(w http.ResponseWriter, r *http.Request) {
	req, err := decodeUpdateTypeRequest(r)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.UpdateDocType(r.Context(), r.PathValue("space_id"), r.PathValue("type_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeleteDocType(w http.ResponseWriter, r *http.Request) {
	if err := s.lifecycle.DeleteDocType(r.Context(), r.PathValue("space_id"), r.PathValue("type_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleGetTypeUsage(w http.ResponseWriter, r *http.Request) {
	res, err := s.lifecycle.GetTypeUsage(r.Context(), r.PathValue("space_id"), r.PathValue("type_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeleteItemType(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.DeleteTypeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	affected, newVer, err := s.lifecycle.DeleteTypeAtomic(r.Context(), r.PathValue("space_id"), r.PathValue("type_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected_count": affected, "config_version": newVer})
}

func (s *Server) handleCreateStage(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.CreateStageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if req.ItemTypeID == "" {
		req.ItemTypeID = r.PathValue("type_id")
	}
	res, err := s.lifecycle.CreateStage(r.Context(), r.PathValue("space_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleUpdateStage(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.UpdateStageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.UpdateStage(r.Context(), r.PathValue("space_id"), r.PathValue("stage_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetStageUsage(w http.ResponseWriter, r *http.Request) {
	res, err := s.lifecycle.GetStageUsage(r.Context(), r.PathValue("space_id"), r.PathValue("stage_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeleteStage(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.DeleteStageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	affected, newVer, err := s.lifecycle.DeleteStageAtomic(r.Context(), r.PathValue("space_id"), r.PathValue("stage_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"affected_count": affected, "config_version": newVer})
}

func (s *Server) handleLifecycleCapture(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.CaptureRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	nd, lc, err := s.lifecycle.Capture(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"node": nd, "lifecycle": lc})
}

func (s *Server) handleListLifecycleItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var needsReview, isPinned *bool
	if v := q.Get("needs_review"); v != "" {
		b := v == "true" || v == "1"
		needsReview = &b
	}
	if v := q.Get("is_pinned"); v != "" {
		b := v == "true" || v == "1"
		isPinned = &b
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	res, err := s.lifecycle.ListItems(r.Context(), r.PathValue("space_id"), lifecycle.ListItemsQuery{
		View:          q.Get("view"),
		SubFilter:     q.Get("status"),
		ItemTypeID:    q.Get("item_type_id"),
		StageID:       q.Get("stage_id"),
		NeedsReview:   needsReview,
		IsPinned:      isPinned,
		Query:         q.Get("q"),
		Sort:          q.Get("sort"),
		IncludePaused: q.Get("include_paused") == "true" || q.Get("include_paused") == "1",
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetNodeLifecycle(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.GetNodeLifecycle(r.Context(), nd.SpaceID, nd.ID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleEnrollNodeLifecycle(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req lifecycle.EnrollRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.Enroll(r.Context(), nd.SpaceID, nd.ID, req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleUpdateNodeLifecycle(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req lifecycle.UpdateLifecycleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.Update(r.Context(), nd.SpaceID, nd.ID, req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDetachNodeLifecycle(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	expVer, _ := strconv.Atoi(r.URL.Query().Get("expected_lifecycle_version"))
	if expVer == 0 {
		var body struct {
			ExpectedLifecycleVersion int `json:"expected_lifecycle_version"`
		}
		_ = decodeJSON(r, &body)
		expVer = body.ExpectedLifecycleVersion
	}
	if err := s.lifecycle.Detach(r.Context(), nd.SpaceID, nd.ID, expVer, actorFromRequest(r)); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReviewCheckin(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req struct {
		ExpectedLifecycleVersion int    `json:"expected_lifecycle_version"`
		Note                     string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.ReviewCheckin(r.Context(), nd.SpaceID, nd.ID, req.ExpectedLifecycleVersion, req.Note, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRestoreFromArchive(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req lifecycle.RestoreArchiveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.RestoreFromArchive(r.Context(), nd.SpaceID, nd.ID, req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListNodeLifecycleEvents(w http.ResponseWriter, r *http.Request) {
	nd, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.lifecycle.ListNodeEvents(r.Context(), nd.SpaceID, nd.ID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": res})
}

func (s *Server) handleBatchArchiveDone(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.BatchArchiveDoneRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	batchID, affected, undoUntil, err := s.lifecycle.BatchArchiveDone(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch_id":       batchID,
		"affected_count": affected,
		"undo_until":     undoUntil,
	})
}

func (s *Server) handleUndoBatch(w http.ResponseWriter, r *http.Request) {
	restored, skipped, err := s.lifecycle.UndoBatch(r.Context(), r.PathValue("space_id"), r.PathValue("batch_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restored_count": restored,
		"skipped":        skipped,
	})
}

func (s *Server) handleBatchTriage(w http.ResponseWriter, r *http.Request) {
	var req lifecycle.BatchTriageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	affected, skipped, err := s.lifecycle.BatchTriage(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"affected_count": affected,
		"skipped":        skipped,
	})
}
