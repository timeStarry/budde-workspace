package httpapp

import (
	"encoding/json"
	"net/http"

	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.shares.ListShares(r.Context(), q.Get("space_id"), q.Get("node_id"), q.Get("status"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListNodeShares(w http.ResponseWriter, r *http.Request) {
	items, err := s.shares.ListShares(r.Context(), "", r.PathValue("node_id"), "")
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	var req egress.CreateShareRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	created, err := s.shares.CreateShare(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateShare(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r, &raw); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	var req egress.UpdateShareRequest
	if b, ok := raw["custom_slug"]; ok {
		req.CustomSlugSet = true
		var slug *string
		if string(b) != "null" {
			_ = json.Unmarshal(b, &slug)
		}
		req.CustomSlug = slug
	}
	if b, ok := raw["password"]; ok && string(b) != "null" {
		_ = json.Unmarshal(b, &req.Password)
	}
	if b, ok := raw["clear_password"]; ok {
		_ = json.Unmarshal(b, &req.ClearPassword)
	}
	if b, ok := raw["ttl_hours"]; ok && string(b) != "null" {
		_ = json.Unmarshal(b, &req.TTLHours)
	}
	if b, ok := raw["clear_expiry"]; ok {
		_ = json.Unmarshal(b, &req.ClearExpiry)
	}
	if b, ok := raw["show_toc"]; ok && string(b) != "null" {
		_ = json.Unmarshal(b, &req.ShowTOC)
	}
	if b, ok := raw["allow_raw_download"]; ok && string(b) != "null" {
		_ = json.Unmarshal(b, &req.AllowRawDownload)
	}
	updated, err := s.shares.UpdateShare(r.Context(), r.PathValue("share_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleRevokeShare(w http.ResponseWriter, r *http.Request) {
	revoked, err := s.shares.RevokeShare(r.Context(), r.PathValue("share_id"), "manual", actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, revoked)
}

func (s *Server) handleRestoreShare(w http.ResponseWriter, r *http.Request) {
	restored, err := s.shares.RestoreShare(r.Context(), r.PathValue("share_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, restored)
}

func (s *Server) handleListPublishTargets(w http.ResponseWriter, r *http.Request) {
	items, err := s.publish.ListTargets(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreatePublishTarget(w http.ResponseWriter, r *http.Request) {
	var req egress.CreatePublishTargetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	created, err := s.publish.CreateTarget(r.Context(), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdatePublishTarget(w http.ResponseWriter, r *http.Request) {
	var req egress.UpdatePublishTargetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	updated, err := s.publish.UpdateTarget(r.Context(), r.PathValue("target_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeletePublishTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.publish.DeleteTarget(r.Context(), r.PathValue("target_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePingPublishTarget(w http.ResponseWriter, r *http.Request) {
	res, err := s.publish.PingTarget(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListNodePublications(w http.ResponseWriter, r *http.Request) {
	items, err := s.publish.ListNodePublications(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleTriggerPublish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetID       string `json:"target_id"`
		Action         string `json:"action"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	pub, err := s.publish.TriggerPublish(r.Context(), r.PathValue("node_id"), req.TargetID, req.Action, req.IdempotencyKey, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusAccepted, pub)
}

func (s *Server) handleCancelPublish(w http.ResponseWriter, r *http.Request) {
	pub, err := s.publish.CancelPendingPublish(r.Context(), r.PathValue("publication_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, pub)
}

func (s *Server) handleListPublishLogs(w http.ResponseWriter, r *http.Request) {
	items, err := s.publish.ListDeliveryLogs(r.Context(), r.PathValue("publication_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleApproveEgressApproval(w http.ResponseWriter, r *http.Request) {
	res, err := s.mcp.ApproveEgressApproval(r.Context(), r.PathValue("approval_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRejectEgressApproval(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.RejectEgressApproval(r.Context(), r.PathValue("approval_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}
