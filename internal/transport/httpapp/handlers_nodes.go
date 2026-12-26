package httpapp

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
)

func (s *Server) handleGetTree(w http.ResponseWriter, r *http.Request) {
	var parentID *string
	if p := r.URL.Query().Get("parent_id"); p != "" {
		parentID = &p
	}
	depth := 0
	if dStr := r.URL.Query().Get("depth"); dStr != "" {
		parsed, err := strconv.Atoi(dStr)
		if err != nil || parsed < 1 || parsed > 32 {
			writeErrorCode(w, r, errs.ErrValidationFailed, "depth must be 1..32")
			return
		}
		depth = parsed
	}
	res, err := s.nodes.GetTree(r.Context(), r.PathValue("space_id"), parentID, depth)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	items, err := s.nodes.ListTrash(r.Context(), r.PathValue("space_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.CreateNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.CreateNode(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	detail, err := s.nodes.GetNode(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.UpdateNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.UpdateNodeContent(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateNodeMetadata(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r, &raw); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req workspace.UpdateNodeMetadataRequest
	if b, ok := raw["expected_revision"]; ok {
		if err := json.Unmarshal(b, &req.ExpectedRevision); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid expected_revision")
			return
		}
	}
	if b, ok := raw["title"]; ok {
		var t string
		if err := json.Unmarshal(b, &t); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid title")
			return
		}
		req.Title = &t
	}
	if b, ok := raw["slug"]; ok {
		var sl string
		if err := json.Unmarshal(b, &sl); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid slug")
			return
		}
		req.Slug = &sl
	}
	if b, ok := raw["icon"]; ok {
		req.IconSet = true
		if string(b) != "null" {
			var ic space.Icon
			if err := json.Unmarshal(b, &ic); err != nil {
				writeErrorCode(w, r, errs.ErrValidationFailed, "invalid icon")
				return
			}
			req.Icon = &ic
		}
	}
	if b, ok := raw["tags"]; ok {
		req.TagsSet = true
		var tags []string
		if err := json.Unmarshal(b, &tags); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid tags")
			return
		}
		req.Tags = tags
	}
	if b, ok := raw["doc_type"]; ok {
		var dt string
		if err := json.Unmarshal(b, &dt); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid doc_type")
			return
		}
		req.DocType = &dt
	}
	if b, ok := raw["item_type_id"]; ok {
		req.ItemTypeIDSet = true
		if string(b) != "null" {
			var tid string
			if err := json.Unmarshal(b, &tid); err != nil {
				writeErrorCode(w, r, errs.ErrValidationFailed, "invalid item_type_id")
				return
			}
			req.ItemTypeID = &tid
		}
	}
	if b, ok := raw["cover"]; ok {
		req.CoverSet = true
		if string(b) != "null" {
			var cv workspace.DocumentCover
			if err := json.Unmarshal(b, &cv); err != nil {
				writeErrorCode(w, r, errs.ErrValidationFailed, "invalid cover")
				return
			}
			req.Cover = &cv
		}
	}
	if b, ok := raw["meta"]; ok {
		req.MetaSet = true
		if string(b) != "null" {
			var meta map[string]any
			if err := json.Unmarshal(b, &meta); err != nil {
				writeErrorCode(w, r, errs.ErrValidationFailed, "invalid meta")
				return
			}
			req.Meta = meta
		}
	}
	summary, err := s.nodes.UpdateNodeMetadata(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	count, err := s.nodes.DeleteNode(r.Context(), r.PathValue("node_id"), mode, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted_count": count})
}

func (s *Server) handleRestoreNode(w http.ResponseWriter, r *http.Request) {
	detail, fallback, err := s.nodes.RestoreNode(r.Context(), r.PathValue("node_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"node":             detail,
		"fallback_to_root": fallback,
	})
}

func (s *Server) handlePurgeNode(w http.ResponseWriter, r *http.Request) {
	count, err := s.nodes.PurgeNode(r.Context(), r.PathValue("node_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"purged_count": count})
}

func (s *Server) handleMovePreflight(w http.ResponseWriter, r *http.Request) {
	var req workspace.MoveNodePreflightRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.nodes.MovePreflight(r.Context(), r.PathValue("node_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMoveNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.MoveNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.nodes.MoveNode(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListRevisions(w http.ResponseWriter, r *http.Request) {
	items, err := s.nodes.ListRevisions(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetRevision(w http.ResponseWriter, r *http.Request) {
	rev, err := strconv.Atoi(r.PathValue("revision"))
	if err != nil || rev < 1 {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid revision number")
		return
	}
	detail, err := s.nodes.GetRevision(r.Context(), r.PathValue("node_id"), rev)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleDiffRevisions(w http.ResponseWriter, r *http.Request) {
	fromRev, err1 := strconv.Atoi(r.URL.Query().Get("from"))
	toRev, err2 := strconv.Atoi(r.URL.Query().Get("to"))
	if err1 != nil || err2 != nil || fromRev < 1 || toRev < 1 {
		writeErrorCode(w, r, errs.ErrValidationFailed, "from and to query params must be positive integers")
		return
	}
	diff, err := s.nodes.DiffRevisions(r.Context(), r.PathValue("node_id"), fromRev, toRev)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from": fromRev,
		"to":   toRev,
		"diff": diff,
	})
}

func (s *Server) handleRevertNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.RevertNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.RevertNode(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleGetNodeLinks(w http.ResponseWriter, r *http.Request) {
	res, err := s.nodes.GetNodeLinks(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	spaceID := r.URL.Query().Get("space_id")
	includeArchived := r.URL.Query().Get("include_archived") == "true"
	limit := 20
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil {
			limit = parsed
		}
	}
	res, err := s.nodes.Search(r.Context(), q, spaceID, includeArchived, limit)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
