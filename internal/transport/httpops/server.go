package httpops

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/timeStarry/budde-workspace/internal/infra/metrics"
)

// ReadinessChecker verifies dependencies required for /readyz.
type ReadinessChecker struct {
	PingDB    func(ctx context.Context) error
	BlobRoot  string
	Registry  *metrics.Registry
	IsDrained func() bool
}

// NewHandler serves strictly internal /healthz, /readyz, and /metrics endpoints (BUDDE_OPS_LISTEN).
func NewHandler(rc ReadinessChecker) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if rc.IsDrained != nil && rc.IsDrained() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "draining"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		checks := map[string]string{}
		ready := true

		if rc.PingDB != nil {
			if err := rc.PingDB(ctx); err != nil {
				checks["postgres"] = "error: " + err.Error()
				ready = false
			} else {
				checks["postgres"] = "ok"
			}
		}
		if rc.BlobRoot != "" {
			if info, err := os.Stat(rc.BlobRoot); err != nil || !info.IsDir() {
				checks["blob_store"] = "error"
				ready = false
			} else {
				checks["blob_store"] = "ok"
			}
		}
		if _, err := exec.LookPath("pg_dump"); err == nil {
			checks["snapshot_tools"] = "ok"
		} else {
			checks["snapshot_tools"] = "optional_missing"
		}

		status := http.StatusOK
		label := "ready"
		if !ready {
			status = http.StatusServiceUnavailable
			label = "not_ready"
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": label,
			"checks": checks,
		})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(rc.Registry.RenderOpenMetrics()))
	})
	return mux
}
