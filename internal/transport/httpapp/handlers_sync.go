package httpapp

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"

	"github.com/timeStarry/budde-workspace/internal/app/portability"
	syncsvc "github.com/timeStarry/budde-workspace/internal/app/sync"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func (s *Server) handleSyncHealth(w http.ResponseWriter, r *http.Request) {
	sum, err := s.sync.GetHealthSummary(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

// --- Layer 1: Storage Endpoints ---

func (s *Server) handleListStorageEndpoints(w http.ResponseWriter, r *http.Request) {
	items, err := s.sync.ListEndpoints(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateStorageEndpoint(w http.ResponseWriter, r *http.Request) {
	var req syncsvc.CreateStorageEndpointRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	dto, err := s.sync.CreateEndpoint(r.Context(), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

func (s *Server) handleUpdateStorageEndpoint(w http.ResponseWriter, r *http.Request) {
	var req syncsvc.UpdateStorageEndpointRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	dto, err := s.sync.UpdateEndpoint(r.Context(), r.PathValue("endpoint_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) handleDeleteStorageEndpoint(w http.ResponseWriter, r *http.Request) {
	if err := s.sync.DeleteEndpoint(r.Context(), r.PathValue("endpoint_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestStorageEndpoint(w http.ResponseWriter, r *http.Request) {
	diag, err := s.sync.TestEndpointConnection(r.Context(), r.PathValue("endpoint_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, diag)
}

func (s *Server) handleListSyncTargets(w http.ResponseWriter, r *http.Request) {
	items, err := s.sync.ListTargets(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateSyncTarget(w http.ResponseWriter, r *http.Request) {
	var req syncsvc.CreateSyncTargetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	dto, err := s.sync.CreateTarget(r.Context(), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

func (s *Server) handleUpdateSyncTarget(w http.ResponseWriter, r *http.Request) {
	var req syncsvc.CreateSyncTargetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid request body"))
		return
	}
	dto, err := s.sync.UpdateTarget(r.Context(), r.PathValue("target_id"), req)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) handleDeleteSyncTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.sync.DeleteTarget(r.Context(), r.PathValue("target_id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestSyncTarget(w http.ResponseWriter, r *http.Request) {
	diag, err := s.sync.TestConnection(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, diag)
}

func (s *Server) handleRunSyncTarget(w http.ResponseWriter, r *http.Request) {
	run, err := s.sync.TriggerRun(r.Context(), r.PathValue("target_id"), "manual")
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handlePauseSyncTarget(w http.ResponseWriter, r *http.Request) {
	dto, err := s.sync.PauseTarget(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) handleResumeSyncTarget(w http.ResponseWriter, r *http.Request) {
	dto, err := s.sync.ResumeTarget(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) handleListSyncRuns(w http.ResponseWriter, r *http.Request) {
	items, err := s.sync.ListRuns(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListSyncErrors(w http.ResponseWriter, r *http.Request) {
	items, err := s.sync.ListErrors(r.Context(), r.PathValue("target_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// --- Portable Bundle Export ---

func (s *Server) handleListExportJobs(w http.ResponseWriter, r *http.Request) {
	items, err := s.exports.ListJobs(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateExportJob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ScopeMode string  `json:"scope_mode"`
		SpaceID   *string `json:"space_id"`
	}
	_ = decodeJSON(r, &req)
	actor := actorFromRequest(r)
	job, err := s.exports.CreateExport(r.Context(), actor.ID, req.ScopeMode, req.SpaceID, true)
	if err != nil {
		if ae, ok := errs.AsAppError(err); ok && ae.Code == errs.ErrExportConcurrencyLimit {
			w.Header().Set("Retry-After", "5")
		}
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) handleGetExportJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.exports.GetJob(r.Context(), r.PathValue("job_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleDownloadExportJob(w http.ResponseWriter, r *http.Request) {
	p, err := s.exports.GetDownloadPath(r.Context(), r.PathValue("job_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="budde-bundle-`+filepath.Base(p)+`"`)
	http.ServeFile(w, r, p)
}

// --- Mandatory Dry-Run Import & Rollback ---

func (s *Server) handleImportDryRun(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, r, s.logger, errs.New(errs.ErrPayloadTooLarge, "import archive exceeds upload limit"))
			return
		}
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "multipart zip upload required"))
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "file field is required"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrPayloadTooLarge, "import file too large"))
		return
	}
	importerType := r.FormValue("importer_type")
	var tgtPtr *string
	if ts := r.FormValue("target_space_id"); ts != "" {
		tgtPtr = &ts
	}
	rep, err := s.imports.DryRunZip(r.Context(), importerType, tgtPtr, data)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	var req portability.CommitRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrImportDryRunRequired, "valid plan_id JSON body required"))
		return
	}
	actor := actorFromRequest(r)
	batch, err := s.imports.Commit(r.Context(), req, actor.ID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) handleListImportBatches(w http.ResponseWriter, r *http.Request) {
	items, err := s.imports.ListBatches(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleImportRollbackPreflight(w http.ResponseWriter, r *http.Request) {
	rep, err := s.imports.RollbackPreflight(r.Context(), r.PathValue("batch_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleImportRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	_ = decodeJSON(r, &req)
	batch, err := s.imports.Rollback(r.Context(), r.PathValue("batch_id"), req.Mode)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}
