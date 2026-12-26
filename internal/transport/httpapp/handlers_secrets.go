package httpapp

import (
	"encoding/json"
	"net/http"

	secretapp "github.com/timeStarry/budde-workspace/internal/app/secret"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
)

func (s *Server) handleListSecrets(w http.ResponseWriter, r *http.Request) {
	items, err := s.secrets.ListSecrets(r.Context(), r.PathValue("space_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateSecret(w http.ResponseWriter, r *http.Request) {
	var req secretapp.CreateSecretRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	created, err := s.secrets.CreateSecret(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateSecret(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r, &raw); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	var req secretapp.UpdateSecretRequest
	if b, ok := raw["label"]; ok {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid label")
			return
		}
		req.Label = &v
	}
	if b, ok := raw["secret_kind"]; ok {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid secret_kind")
			return
		}
		req.SecretKind = &v
	}
	if b, ok := raw["value"]; ok {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid value")
			return
		}
		req.Value = &v
	}
	if b, ok := raw["node_id"]; ok {
		req.NodeIDSet = true
		if string(b) != "null" {
			var v string
			if err := json.Unmarshal(b, &v); err != nil {
				writeErrorCode(w, r, errs.ErrValidationFailed, "invalid node_id")
				return
			}
			req.NodeID = &v
		}
	}
	if b, ok := raw["agent_policy"]; ok {
		var pol dsec.AgentPolicy
		if err := json.Unmarshal(b, &pol); err != nil {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid agent_policy")
			return
		}
		req.AgentPolicy = &pol
	}
	updated, err := s.secrets.UpdateSecret(r.Context(), r.PathValue("secret_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteSecret(w http.ResponseWriter, r *http.Request) {
	if err := s.secrets.DeleteSecret(r.Context(), r.PathValue("secret_id"), actorFromRequest(r)); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRevealSecret(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	res, err := s.secrets.RevealSecret(r.Context(), r.PathValue("secret_id"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRevealSecretBySlug(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	res, err := s.secrets.RevealSecretBySlug(r.Context(), r.PathValue("space_id"), r.PathValue("slug"), actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSealNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.SealNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.SealNode(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateSealedNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.UpdateSealedNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.UpdateSealedNode(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUnsealNode(w http.ResponseWriter, r *http.Request) {
	var req workspace.UnsealNodeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	detail, err := s.nodes.UnsealNode(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
