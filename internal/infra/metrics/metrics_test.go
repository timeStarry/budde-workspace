package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistryCountersHistogramsAndSnapshot(t *testing.T) {
	reg := NewRegistry()
	reg.SetVersion("0.5.0")

	reg.Inc("budde_egress_policy_denials_total", "channel", "share", "reason", "node_sealed")
	reg.Add("budde_egress_policy_denials_total", 2, "channel", "share", "reason", "node_sealed")
	reg.ObserveMCPToolCall("publish_html_artifact", true, 42*time.Millisecond)
	reg.ObserveMCPToolCall("get_node", false, 8*time.Millisecond)

	snap := &ScrapeSnapshot{
		HasReadiness:        true,
		Ready:               true,
		DBUp:                true,
		BlobStoreUp:         true,
		HasDBPool:           true,
		DBPoolAcquired:      2,
		DBPoolIdle:          4,
		DBPoolTotal:         6,
		DBPoolMax:           20,
		HasDomain:           true,
		SpacesActive:        6,
		NodesMarkdown:       1760,
		NodesHTMLArtifact:   2,
		NodesSealed:         3,
		MediaBlobsActive:    120,
		MediaBlobsBytes:     52428800,
		SyncTargetsEnabled:  1,
		SyncTargetsDegraded: 0,
		SyncLastRunSuccess:  1,
		SyncLastSuccessUnix: 1798300000,
		SyncRunsFailed24h:   0,
	}

	out := reg.RenderOpenMetricsWithSnapshot(snap)
	expectedSubstrings := []string{
		"budde_up 1",
		`budde_info{version="0.5.0"} 1`,
		"budde_ready 1",
		"budde_db_up 1",
		"budde_blob_store_up 1",
		"budde_db_pool_acquired_conns 2",
		`budde_nodes_active_total{kind="markdown"} 1760`,
		`budde_nodes_active_total{kind="html_artifact"} 2`,
		"budde_nodes_sealed_total 3",
		"budde_sync_last_run_success 1",
		"# TYPE budde_egress_policy_denials_total counter",
		`budde_egress_policy_denials_total{channel="share",reason="node_sealed"} 3`,
		`budde_mcp_tool_calls_total{tool="publish_html_artifact",outcome="ok"} 1`,
		`budde_mcp_tool_calls_total{tool="get_node",outcome="error"} 1`,
		`budde_mcp_tool_duration_seconds_count{tool="publish_html_artifact"} 1`,
		"go_goroutines ",
		"go_memstats_alloc_bytes ",
	}
	for _, sub := range expectedSubstrings {
		if !strings.Contains(out, sub) {
			t.Errorf("expected metrics output to contain %q, got:\n%s", sub, out)
		}
	}
}

func TestInstrumentHTTPPreservesFlusherAndNormalizesRoutes(t *testing.T) {
	reg := NewRegistry()

	var flushed bool
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/events/stream" {
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
				flushed = true
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})

	wrapped := reg.InstrumentHTTP("app", base)

	// 1. Regular API call with ULID path should normalize to /api/v1/nodes
	rec1 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/01MASSBATJZ2FG15Q449HA5264", nil))
	if rec1.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec1.Code)
	}

	// 2. SSE call must preserve http.Flusher and NOT pollute latency histogram
	rec2 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil))
	if !flushed {
		t.Fatalf("expected InstrumentHTTP to preserve http.Flusher")
	}

	out := reg.RenderOpenMetrics()
	if !strings.Contains(out, `http_requests_total{surface="app",method="POST",route="/api/v1/nodes",status_class="2xx"} 1`) {
		t.Errorf("missing normalized API counter in:\n%s", out)
	}
	if !strings.Contains(out, `http_requests_total{surface="app",method="GET",route="/api/v1/events/stream",status_class="2xx"} 1`) {
		t.Errorf("missing SSE counter in:\n%s", out)
	}
	if !strings.Contains(out, `http_request_duration_seconds_count{surface="app"} 1`) {
		t.Errorf("expected exactly 1 histogram sample (SSE excluded), got:\n%s", out)
	}
	if !strings.Contains(out, `budde_http_in_flight_requests{surface="app"} 0`) {
		t.Errorf("expected in-flight gauge to return to 0, got:\n%s", out)
	}
}
