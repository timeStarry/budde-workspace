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

// ReadinessChecker verifies dependencies required for /readyz and /metrics telemetry.
type ReadinessChecker struct {
	Version         string
	PingDB          func(ctx context.Context) error
	BlobRoot        string
	Registry        *metrics.Registry
	IsDrained       func() bool
	CollectSnapshot func(ctx context.Context) metrics.ScrapeSnapshot
}

func (rc ReadinessChecker) evaluateReadiness(ctx context.Context) (ready, dbUp, blobUp bool, checks map[string]string) {
	checks = map[string]string{}
	ready = true
	dbUp = true
	blobUp = true

	if rc.IsDrained != nil && rc.IsDrained() {
		checks["state"] = "draining"
		return false, false, false, checks
	}

	if rc.PingDB != nil {
		if err := rc.PingDB(ctx); err != nil {
			checks["postgres"] = "error: " + err.Error()
			ready = false
			dbUp = false
		} else {
			checks["postgres"] = "ok"
		}
	}
	if rc.BlobRoot != "" {
		if info, err := os.Stat(rc.BlobRoot); err != nil || !info.IsDir() {
			checks["blob_store"] = "error"
			ready = false
			blobUp = false
		} else {
			checks["blob_store"] = "ok"
		}
	}
	if _, err := exec.LookPath("pg_dump"); err == nil {
		checks["snapshot_tools"] = "ok"
	} else {
		checks["snapshot_tools"] = "optional_missing"
	}
	return ready, dbUp, blobUp, checks
}

// NewHandler serves strictly internal /healthz, /readyz, and /metrics endpoints (BUDDE_OPS_LISTEN).
func NewHandler(rc ReadinessChecker) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		payload := map[string]any{"ok": true, "status": "ok"}
		if rc.Version != "" {
			payload["version"] = rc.Version
		}
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if rc.IsDrained != nil && rc.IsDrained() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "status": "draining"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		ready, _, _, checks := rc.evaluateReadiness(ctx)
		status := http.StatusOK
		label := "ready"
		if !ready {
			status = http.StatusServiceUnavailable
			label = "not_ready"
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     ready,
			"status": label,
			"checks": checks,
		})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		var snap metrics.ScrapeSnapshot
		if rc.CollectSnapshot != nil {
			snap = rc.CollectSnapshot(ctx)
		}
		ready, dbUp, blobUp, _ := rc.evaluateReadiness(ctx)
		snap.HasReadiness = true
		snap.Ready = ready
		snap.DBUp = dbUp
		snap.BlobStoreUp = blobUp

		_, _ = w.Write([]byte(rc.Registry.RenderOpenMetricsWithSnapshot(&snap)))
	})
	return mux
}
