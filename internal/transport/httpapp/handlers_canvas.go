package httpapp

import (
	"net/http"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func (s *Server) handleCreateCanvas(w http.ResponseWriter, r *http.Request) {
	if s.canvas == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "canvas service not enabled")
		return
	}
	var req editor.CreateCanvasRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.canvas.CreateCanvasNode(r.Context(), r.PathValue("space_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleGetCanvas(w http.ResponseWriter, r *http.Request) {
	if s.canvas == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "canvas service not enabled")
		return
	}
	res, err := s.canvas.GetCanvas(r.Context(), r.PathValue("node_id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSaveCanvas(w http.ResponseWriter, r *http.Request) {
	if s.canvas == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "canvas service not enabled")
		return
	}
	var req editor.SaveCanvasRequest
	r.Body = http.MaxBytesReader(w, r.Body, editor.MaxCanvasSceneBytes+editor.MaxCanvasSVGBytes+64*1024)
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	res, err := s.canvas.SaveCanvasScene(r.Context(), r.PathValue("node_id"), req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleApplySemanticCanvas(w http.ResponseWriter, r *http.Request) {
	if s.canvas == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "canvas service not enabled")
		return
	}
	var req editor.UpsertSemanticDiagramRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	req.NodeID = r.PathValue("node_id")
	res, err := s.canvas.UpsertSemanticDiagram(r.Context(), "", req, actorFromRequest(r))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
