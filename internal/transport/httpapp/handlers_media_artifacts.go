package httpapp

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

func (s *Server) handleMediaPreflight(w http.ResponseWriter, r *http.Request) {
	var req editor.MediaPreflightRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.media.Preflight(r.Context(), r.PathValue("space_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMediaUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid multipart upload")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, security.MaxAttachmentBytes+1))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	stripEXIF := r.FormValue("strip_exif") == "true"
	res, err := s.media.Upload(r.Context(), r.PathValue("space_id"), hdr.Filename, data, stripEXIF)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleMediaGetByHash(w http.ResponseWriter, r *http.Request) {
	mf, err := s.media.OpenByHash(r.Context(), r.PathValue("space_id"), r.PathValue("sha256"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	defer mf.File.Close()
	serveMediaFile(w, r, mf)
}

func (s *Server) handleMediaGetByID(w http.ResponseWriter, r *http.Request) {
	mf, err := s.media.OpenByID(r.Context(), r.PathValue("space_id"), r.PathValue("blob_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	defer mf.File.Close()
	serveMediaFile(w, r, mf)
}

func serveMediaFile(w http.ResponseWriter, r *http.Request, mf *editor.MediaFile) {
	h := w.Header()
	h.Set("Content-Type", mf.MIMEType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	if mf.IsSVG {
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		if r.Header.Get("Sec-Fetch-Dest") == "document" {
			h.Set("Content-Disposition", formatAttachment(mf.OrigName, "image.svg"))
		}
	} else if !strings.HasPrefix(mf.MIMEType, "image/") && !strings.HasPrefix(mf.MIMEType, "audio/") && !strings.HasPrefix(mf.MIMEType, "video/") {
		h.Set("Content-Disposition", formatAttachment(mf.OrigName, "download."+mf.Ext))
	}
	http.ServeContent(w, r, mf.OrigName, mf.Info.ModTime(), mf.File)
}

func (s *Server) handleCreateArtifact(w http.ResponseWriter, r *http.Request) {
	spaceID := r.PathValue("space_id")
	actor := actorFromRequest(r)

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "application/json") {
		var req struct {
			StagingUploadID string  `json:"staging_upload_id"`
			EntryPath       string  `json:"entry_path"`
			Title           string  `json:"title"`
			ParentID        *string `json:"parent_id"`
			CSPProfile      string  `json:"csp_profile"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, r, s.logger, err)
			return
		}
		res, err := s.artifacts.ConfirmStagedArtifact(r.Context(), spaceID, req.StagingUploadID, req.EntryPath, req.Title, req.ParentID, req.CSPProfile, actor)
		if err != nil {
			writeError(w, r, s.logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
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
	data, err := io.ReadAll(io.LimitReader(file, 55*1024*1024))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	var parentID *string
	if p := strings.TrimSpace(r.FormValue("parent_id")); p != "" {
		parentID = &p
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		base := filepath.Base(hdr.Filename)
		title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	bundleKind := strings.TrimSpace(r.FormValue("bundle_kind"))
	entryPath := strings.TrimSpace(r.FormValue("entry_path"))
	cspProfile := strings.TrimSpace(r.FormValue("csp_profile"))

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
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleUpdateArtifact(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("node_id")
	actor := actorFromRequest(r)

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "application/json") {
		var req struct {
			ExpectedRevision int    `json:"expected_revision"`
			ContentHTML      string `json:"content_html"`
			ChangeSource     string `json:"change_source"`
			Summary          string `json:"summary"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, r, s.logger, err)
			return
		}
		res, err := s.artifacts.UpdateSingleFileArtifact(r.Context(), nodeID, req.ExpectedRevision, []byte(req.ContentHTML), req.ChangeSource, req.Summary, actor)
		if err != nil {
			writeError(w, r, s.logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "invalid multipart upload")
		return
	}
	expRev, err := strconv.Atoi(r.FormValue("expected_revision"))
	if err != nil || expRev < 1 {
		writeErrorCode(w, r, errs.ErrValidationFailed, "expected_revision is required")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErrorCode(w, r, errs.ErrValidationFailed, "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 55*1024*1024))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	summary := strings.TrimSpace(r.FormValue("summary"))
	entryPath := strings.TrimSpace(r.FormValue("entry_path"))

	var res editor.ArtifactUploadResponse
	if ext == ".zip" {
		res, err = s.artifacts.UpdateMultiFileArtifact(r.Context(), nodeID, expRev, entryPath, data, summary, actor)
	} else {
		res, err = s.artifacts.UpdateSingleFileArtifact(r.Context(), nodeID, expRev, data, "web_manual", summary, actor)
	}
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleArtifactSession(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFromContext(r.Context())
	var revPtr *int
	if r.Body != nil {
		var req struct {
			Revision *int `json:"revision"`
		}
		_ = decodeJSON(r, &req)
		revPtr = req.Revision
	}
	res, err := s.artifacts.CreateArtifactSession(r.Context(), sess.SessionID, r.PathValue("node_id"), revPtr)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListArtifactFiles(w http.ResponseWriter, r *http.Request) {
	var revPtr *int
	if v := r.URL.Query().Get("revision"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid revision")
			return
		}
		revPtr = &parsed
	}
	res, err := s.artifacts.ListFiles(r.Context(), r.PathValue("node_id"), revPtr)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleArtifactFileContent(w http.ResponseWriter, r *http.Request) {
	relPath := r.URL.Query().Get("path")
	var revPtr *int
	if v := r.URL.Query().Get("revision"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid revision")
			return
		}
		revPtr = &parsed
	}
	res, err := s.artifacts.GetFileContent(r.Context(), r.PathValue("node_id"), relPath, revPtr)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDownloadArtifact(w http.ResponseWriter, r *http.Request) {
	var revPtr *int
	if v := r.URL.Query().Get("revision"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			writeErrorCode(w, r, errs.ErrValidationFailed, "invalid revision")
			return
		}
		revPtr = &parsed
	}
	filename, ct, data, err := s.artifacts.DownloadArtifact(r.Context(), r.PathValue("node_id"), revPtr)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", formatAttachment(filename, "artifact.zip"))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleUpdateArtifactSecurity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CSPProfile               string `json:"csp_profile"`
		ConfirmExternalMediaRisk bool   `json:"confirm_external_media_risk"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if err := s.artifacts.UpdateSecurity(r.Context(), r.PathValue("node_id"), req.CSPProfile, req.ConfirmExternalMediaRisk, actorFromRequest(r)); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"csp_profile": req.CSPProfile})
}

func formatAttachment(name, fallback string) string {
	clean := strings.TrimSpace(name)
	if clean == "" {
		clean = fallback
	}
	return fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(clean))
}
