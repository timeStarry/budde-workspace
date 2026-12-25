package httpapp

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

type errorBody struct {
	Code    errs.Code      `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type errorEnvelope struct {
	Error     errorBody `json:"error"`
	RequestID string    `json:"request_id"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	reqID := requestIDFromContext(r.Context())
	if reqID == "" {
		reqID = id.NewULID()
	}
	if ae, ok := errs.AsAppError(err); ok {
		writeJSON(w, ae.Code.HTTPStatus(), errorEnvelope{
			Error: errorBody{
				Code:    ae.Code,
				Message: ae.Message,
				Details: ae.Details,
			},
			RequestID: reqID,
		})
		return
	}
	if logger != nil {
		logger.Error("unhandled http error", "request_id", reqID, "method", r.Method, "path", r.URL.Path, "err", err)
	}
	writeJSON(w, http.StatusInternalServerError, errorEnvelope{
		Error: errorBody{
			Code:    "ERR_INTERNAL",
			Message: "internal server error",
		},
		RequestID: reqID,
	})
}

func writeErrorCode(w http.ResponseWriter, r *http.Request, code errs.Code, msg string) {
	reqID := requestIDFromContext(r.Context())
	if reqID == "" {
		reqID = id.NewULID()
	}
	writeJSON(w, code.HTTPStatus(), errorEnvelope{
		Error:     errorBody{Code: code, Message: msg},
		RequestID: reqID,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errs.Wrap(errs.ErrValidationFailed, "invalid JSON request body", err)
	}
	return nil
}
