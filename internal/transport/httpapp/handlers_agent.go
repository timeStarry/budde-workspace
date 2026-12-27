package httpapp

import (
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

func (s *Server) requireMCPBearer(next func(http.ResponseWriter, *http.Request, mcp.TokenPrincipal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.mcp == nil {
			writeErrorCode(w, r, errs.ErrNotFound, "agent API unavailable")
			return
		}
		q := r.URL.Query()
		if q.Has("token") || q.Has("access_token") {
			writeErrorCode(w, r, errs.ErrUnauthorized, "tokens in URL query parameters are forbidden")
			return
		}
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(authz) < 8 || !strings.EqualFold(authz[:7], "bearer ") {
			writeErrorCode(w, r, errs.ErrUnauthorized, "missing Bearer token")
			return
		}
		rawBearer := strings.TrimSpace(authz[7:])
		principal, err := s.mcp.AuthenticateBearer(r.Context(), rawBearer, clientIPFromContext(r.Context()))
		if err != nil {
			writeError(w, r, s.logger, err)
			return
		}
		next(w, r, principal)
	}
}

// handleAgentAuthCheck validates a scoped MCP Bearer token with zero side effects (204 No Content).
func (s *Server) handleAgentAuthCheck(w http.ResponseWriter, _ *http.Request, _ mcp.TokenPrincipal) {
	w.WriteHeader(http.StatusNoContent)
}

// handleAgentCreateArtifact allows a scoped MCP token with space write capability to upload
// single-file .html or multi-file .zip artifacts (up to 64 MiB) via multipart/form-data
// without routing multi-megabyte payloads through JSON-RPC context.
func (s *Server) handleAgentCreateArtifact(w http.ResponseWriter, r *http.Request, p mcp.TokenPrincipal) {
	start := time.Now()
	spaceID := strings.TrimSpace(r.PathValue("space_id"))
	spaceSlug, err := s.mcp.AuthorizeAgentHTTPWrite(r.Context(), p, spaceID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid multipart artifact upload")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "file field is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, security.MaxArtifactZipUploadBytes+1))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if int64(len(data)) > security.MaxArtifactZipUploadBytes {
		writeErrorCode(w, r, errs.ErrPayloadTooLarge, "artifact exceeds 64 MiB limit")
		return
	}

	cspProfile := strings.TrimSpace(r.FormValue("csp_profile"))
	if cspProfile == "" {
		cspProfile = "strict_offline"
	}
	if cspProfile != "strict_offline" && cspProfile != "strict_offline_no_eval" {
		writeErrorCode(w, r, errs.ErrValidationFailed, "agent uploads only permit strict_offline or strict_offline_no_eval csp_profile")
		return
	}

	var parentID *string
	if pid := strings.TrimSpace(r.FormValue("parent_id")); pid != "" {
		parentID = &pid
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		base := filepath.Base(hdr.Filename)
		title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	bundleKind := strings.TrimSpace(r.FormValue("bundle_kind"))
	entryPath := strings.TrimSpace(r.FormValue("entry_path"))
	summary := strings.TrimSpace(r.FormValue("summary"))
	actor := workspace.Actor{Type: "agent", ID: p.ID}

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	var res editor.ArtifactUploadResponse
	if bundleKind == "multi_file" || ext == ".zip" {
		res, err = s.artifacts.CreateMultiFileArtifact(r.Context(), spaceID, parentID, title, entryPath, cspProfile, data, actor)
	} else {
		res, err = s.artifacts.CreateSingleFileArtifact(r.Context(), spaceID, parentID, title, cspProfile, data, actor)
	}
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	actID, deepLink, _ := s.mcp.RecordAgentArtifactHTTP(
		r.Context(), p, spaceID, spaceSlug, res.NodeID,
		"agent_upload_html_artifact", summary, clientIPFromContext(r.Context()),
		nil, res.CurrentRevision, res.Bundle.FileCount, int(time.Since(start).Milliseconds()),
	)
	writeJSON(w, http.StatusCreated, map[string]any{
		"node_id":           res.NodeID,
		"space_id":          res.SpaceID,
		"parent_id":         res.ParentID,
		"node_kind":         res.NodeKind,
		"title":             res.Title,
		"current_revision":  res.CurrentRevision,
		"bundle":            res.Bundle,
		"agent_activity_id": actID,
		"deep_link":         deepLink,
	})
}

// handleAgentUpdateArtifact replaces an existing HTML artifact bundle via multipart/form-data
// under OCC expected_revision, preserving node_id and any active public share URL.
func (s *Server) handleAgentUpdateArtifact(w http.ResponseWriter, r *http.Request, p mcp.TokenPrincipal) {
	start := time.Now()
	nodeID := strings.TrimSpace(r.PathValue("node_id"))
	spaceID, spaceSlug, err := s.mcp.ResolveAgentArtifactNodeSpace(r.Context(), p, nodeID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid multipart artifact upload")
		return
	}
	expRev, err := strconv.Atoi(strings.TrimSpace(r.FormValue("expected_revision")))
	if err != nil || expRev < 1 {
		writeErrorCode(w, r, errs.ErrValidationFailed, "expected_revision >= 1 is required")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "file field is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, security.MaxArtifactZipUploadBytes+1))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if int64(len(data)) > security.MaxArtifactZipUploadBytes {
		writeErrorCode(w, r, errs.ErrPayloadTooLarge, "artifact exceeds 64 MiB limit")
		return
	}

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	bundleKind := strings.TrimSpace(r.FormValue("bundle_kind"))
	entryPath := strings.TrimSpace(r.FormValue("entry_path"))
	summary := strings.TrimSpace(r.FormValue("summary"))
	actor := workspace.Actor{Type: "agent", ID: p.ID}

	var res editor.ArtifactUploadResponse
	if bundleKind == "multi_file" || ext == ".zip" {
		res, err = s.artifacts.UpdateMultiFileArtifact(r.Context(), nodeID, expRev, entryPath, data, summary, actor)
	} else {
		res, err = s.artifacts.UpdateSingleFileArtifact(r.Context(), nodeID, expRev, data, "mcp_artifact", summary, actor)
	}
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	revBefore := expRev
	actID, deepLink, activeShareURL := s.mcp.RecordAgentArtifactHTTP(
		r.Context(), p, spaceID, spaceSlug, res.NodeID,
		"agent_update_html_artifact", summary, clientIPFromContext(r.Context()),
		&revBefore, res.CurrentRevision, res.Bundle.FileCount, int(time.Since(start).Milliseconds()),
	)
	resp := map[string]any{
		"node_id":           res.NodeID,
		"space_id":          res.SpaceID,
		"parent_id":         res.ParentID,
		"node_kind":         res.NodeKind,
		"title":             res.Title,
		"current_revision":  res.CurrentRevision,
		"bundle":            res.Bundle,
		"agent_activity_id": actID,
		"deep_link":         deepLink,
	}
	if activeShareURL != "" {
		resp["active_share_url"] = activeShareURL
	}
	writeJSON(w, http.StatusOK, resp)
}
