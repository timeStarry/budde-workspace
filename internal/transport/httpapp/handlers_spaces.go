package httpapp

import (
	"net/http"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
)

func (s *Server) handleListSpaces(w http.ResponseWriter, r *http.Request) {
	includeTrashed := r.URL.Query().Get("include_trashed") == "true"
	items, err := s.spaces.ListSpaces(r.Context(), includeTrashed)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateSpace(w http.ResponseWriter, r *http.Request) {
	var req workspace.CreateSpaceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sp, err := s.spaces.CreateSpace(r.Context(), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, sp)
}

func (s *Server) handleUpdateSpace(w http.ResponseWriter, r *http.Request) {
	var req workspace.UpdateSpaceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sp, err := s.spaces.UpdateSpace(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleUpdateEgressPolicy(w http.ResponseWriter, r *http.Request) {
	var req workspace.UpdateEgressPolicyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sp, err := s.spaces.UpdateEgressPolicy(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleArchiveSpace(w http.ResponseWriter, r *http.Request) {
	sp, err := s.spaces.ArchiveSpace(r.Context(), r.PathValue("space_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleUnarchiveSpace(w http.ResponseWriter, r *http.Request) {
	sp, err := s.spaces.UnarchiveSpace(r.Context(), r.PathValue("space_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleSpaceDeletePreflight(w http.ResponseWriter, r *http.Request) {
	res, err := s.spaces.DeletePreflight(r.Context(), r.PathValue("space_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSoftDeleteSpace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfirmSpaceName string `json:"confirm_space_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sp, err := s.spaces.SoftDeleteSpace(r.Context(), r.PathValue("space_id"), req.ConfirmSpaceName, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (s *Server) handleRestoreSpace(w http.ResponseWriter, r *http.Request) {
	sp, renamed, err := s.spaces.RestoreSpace(r.Context(), r.PathValue("space_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"space": sp, "slug_renamed": renamed})
}

func (s *Server) handlePurgeSpace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfirmSpaceName string `json:"confirm_space_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if err := s.spaces.PurgeSpace(r.Context(), r.PathValue("space_id"), req.ConfirmSpaceName, actorFromRequest(r)); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
