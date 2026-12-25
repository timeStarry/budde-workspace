package httpapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
)

func (s *Server) handleEventStream(w http.ResponseWriter, r *http.Request) {
	if s.broker == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "realtime broker unavailable")
		return
	}
	if !s.checkOrigin(r) {
		writeErrorCode(w, r, errs.ErrUnauthorized, "cross-origin SSE stream rejected")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErrorCode(w, r, errs.ErrValidationFailed, "streaming unsupported")
		return
	}

	ch, unsub, err := s.broker.Subscribe()
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	defer unsub()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	// Replay missed events when Last-Event-ID header is provided.
	if rawLast := r.Header.Get("Last-Event-ID"); rawLast != "" {
		if lastSeq, parseErr := strconv.ParseInt(rawLast, 10, 64); parseErr == nil && lastSeq >= 0 {
			missed, fullResync, err := s.broker.CatchUp(r.Context(), lastSeq)
			if err == nil {
				if fullResync {
					_, _ = fmt.Fprint(w, "event: sync.full_resync_required\ndata: {}\n\n")
					flusher.Flush()
				} else {
					for _, evt := range missed {
						writeSSEEvent(w, evt)
					}
					flusher.Flush()
				}
			}
		}
	}

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case evt, open := <-ch:
			if !open {
				return
			}
			writeSSEEvent(w, evt)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, evt realtime.Event) {
	b, err := json.Marshal(evt)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", evt.EventSeq, evt.EventType, b)
}
