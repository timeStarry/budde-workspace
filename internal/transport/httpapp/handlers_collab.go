package httpapp

import (
	"io"
	"net/http"
	"strconv"

	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// --- MCP Token & Audit Control Plane (Owner Cookie Only) ---

func (s *Server) handleListMCPTokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.mcp.ListTokens(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": items})
}

func (s *Server) handleCreateMCPToken(w http.ResponseWriter, r *http.Request) {
	var req mcp.CreateTokenRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.mcp.CreateToken(r.Context(), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleRotateMCPToken(w http.ResponseWriter, r *http.Request) {
	var req mcp.RotateTokenRequest
	_ = decodeJSON(r, &req)
	res, err := s.mcp.RotateToken(r.Context(), r.PathValue("token_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRevokeMCPToken(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.RevokeToken(r.Context(), r.PathValue("token_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUpdateMCPTokenProfile(w http.ResponseWriter, r *http.Request) {
	var req mcp.UpdateAgentProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	tok, err := s.mcp.UpdateTokenProfile(r.Context(), r.PathValue("token_id"), req, true)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok})
}

func (s *Server) handleUploadMCPTokenAvatar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid multipart avatar upload")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, mcp.MaxAgentAvatarBytes+1))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	tok, err := s.mcp.UploadTokenAvatarBytes(r.Context(), r.PathValue("token_id"), data)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok})
}

func (s *Server) handleDeleteMCPTokenAvatar(w http.ResponseWriter, r *http.Request) {
	tok, err := s.mcp.ClearTokenAvatar(r.Context(), r.PathValue("token_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok})
}

func (s *Server) handleGetMCPTokenAvatar(w http.ResponseWriter, r *http.Request) {
	af, err := s.mcp.OpenTokenAvatar(r.Context(), r.PathValue("token_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	defer af.File.Close()
	h := w.Header()
	h.Set("Content-Type", af.MIMEType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	if r.URL.Query().Get("v") != "" {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, max-age=60")
	}
	http.ServeContent(w, r, "avatar", af.Info.ModTime(), af.File)
}

func (s *Server) handleListMCPAuditLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := s.mcp.ListAuditLogs(r.Context(), q.Get("token_id"), q.Get("space_id"), q.Get("tool_name"), limit)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": items})
}

// --- Agent Inbox & Proposals ---

func (s *Server) handleListAgentInbox(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	res, err := s.mcp.ListInbox(r.Context(), q.Get("space_id"), q.Get("status"), q.Get("token_id"), limit)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMarkActivityRead(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.MarkActivityRead(r.Context(), r.PathValue("activity_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMarkAllActivitiesRead(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SpaceID string `json:"space_id"`
	}
	_ = decodeJSON(r, &body)
	updated, err := s.mcp.MarkAllRead(r.Context(), body.SpaceID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated_count": updated})
}

func (s *Server) handleAcceptActivity(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.AcceptActivity(r.Context(), r.PathValue("activity_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetProposal(w http.ResponseWriter, r *http.Request) {
	res, err := s.mcp.GetProposal(r.Context(), r.PathValue("proposal_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePreviewProposal(w http.ResponseWriter, r *http.Request) {
	res, err := s.mcp.PreviewProposal(r.Context(), r.PathValue("proposal_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleApproveProposal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ExpectedRevision int    `json:"expected_revision"`
		MergeStrategy    string `json:"merge_strategy"`
	}
	_ = decodeJSON(r, &body)
	res, err := s.mcp.ApproveProposalWithStrategy(r.Context(), r.PathValue("proposal_id"), body.ExpectedRevision, body.MergeStrategy, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRejectProposal(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.RejectProposal(r.Context(), r.PathValue("proposal_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Inline Comments ---

func (s *Server) handleListNodeComments(w http.ResponseWriter, r *http.Request) {
	items, err := s.mcp.ListComments(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": items})
}

func (s *Server) handleCreateNodeComment(w http.ResponseWriter, r *http.Request) {
	var req mcp.CreateCommentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.mcp.CreateComment(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleResolveComment(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.ResolveComment(r.Context(), r.PathValue("comment_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
