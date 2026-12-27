package metrics

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var defaultDurationBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

type histogramSeries struct {
	counts []uint64
	sum    float64
	total  uint64
}

// ScrapeSnapshot holds scrape-time readiness, DB pool, and cached domain gauges.
type ScrapeSnapshot struct {
	HasReadiness        bool
	Ready               bool
	DBUp                bool
	BlobStoreUp         bool
	HasDBPool           bool
	DBPoolAcquired      int32
	DBPoolIdle          int32
	DBPoolTotal         int32
	DBPoolMax           int32
	HasDomain           bool
	SpacesActive        int64
	NodesMarkdown       int64
	NodesHTMLArtifact   int64
	NodesSealed         int64
	MediaBlobsActive    int64
	MediaBlobsBytes     int64
	SyncTargetsEnabled  int64
	SyncTargetsDegraded int64
	SyncLastRunSuccess  int64
	SyncLastSuccessUnix float64
	SyncRunsFailed24h   int64
}

// Registry stores low-cardinality Prometheus/OpenMetrics counters, histograms, and gauges for /metrics.
type Registry struct {
	startTime time.Time

	mu           sync.Mutex
	version      string
	counters     map[string]map[string]uint64
	httpDuration map[string]*histogramSeries
	mcpDuration  map[string]*histogramSeries
	inFlight     map[string]*atomic.Int64
}

// NewRegistry constructs an initialized metric registry.
func NewRegistry() *Registry {
	return &Registry{
		startTime:    time.Now(),
		version:      "dev",
		counters:     make(map[string]map[string]uint64),
		httpDuration: make(map[string]*histogramSeries),
		mcpDuration:  make(map[string]*histogramSeries),
		inFlight: map[string]*atomic.Int64{
			"app":     {},
			"share":   {},
			"sandbox": {},
		},
	}
}

// SetVersion sets the build version reported in budde_info.
func (r *Registry) SetVersion(v string) {
	if r == nil {
		return
	}
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		trimmed = "dev"
	}
	r.mu.Lock()
	r.version = trimmed
	r.mu.Unlock()
}

// Inc increments a metric counter by 1 with pre-validated low-cardinality labels.
func (r *Registry) Inc(name string, labels ...string) {
	r.Add(name, 1, labels...)
}

// Add increments a metric counter by delta.
func (r *Registry) Add(name string, delta uint64, labels ...string) {
	if r == nil || name == "" {
		return
	}
	labelSuffix := formatLabels(labels)
	r.mu.Lock()
	fam := r.counters[name]
	if fam == nil {
		fam = make(map[string]uint64)
		r.counters[name] = fam
	}
	fam[labelSuffix] += delta
	r.mu.Unlock()
}

// ObserveHTTPRequest records HTTP request counters and optional latency histogram observations.
func (r *Registry) ObserveHTTPRequest(surface, method, route string, statusCode int, dur time.Duration, observeDuration bool) {
	if r == nil {
		return
	}
	surface = sanitizeSurface(surface)
	method = normalizeMethod(method)
	statusClass := formatStatusClass(statusCode)
	r.Inc("http_requests_total", "surface", surface, "method", method, "route", route, "status_class", statusClass)
	if !observeDuration {
		return
	}
	secs := dur.Seconds()
	if secs < 0 || math.IsNaN(secs) || math.IsInf(secs, 0) {
		secs = 0
	}
	r.mu.Lock()
	observeHistogram(r.httpDuration, surface, secs)
	r.mu.Unlock()
}

// ObserveMCPToolCall records an MCP tools/call invocation counter and latency histogram.
func (r *Registry) ObserveMCPToolCall(tool string, ok bool, dur time.Duration) {
	if r == nil {
		return
	}
	toolName := strings.TrimSpace(tool)
	if toolName == "" {
		toolName = "unknown"
	}
	outcome := "ok"
	if !ok {
		outcome = "error"
	}
	r.Inc("budde_mcp_tool_calls_total", "tool", toolName, "outcome", outcome)
	secs := dur.Seconds()
	if secs < 0 || math.IsNaN(secs) || math.IsInf(secs, 0) {
		secs = 0
	}
	r.mu.Lock()
	observeHistogram(r.mcpDuration, toolName, secs)
	r.mu.Unlock()
}

func observeHistogram(m map[string]*histogramSeries, key string, value float64) {
	s := m[key]
	if s == nil {
		s = &histogramSeries{counts: make([]uint64, len(defaultDurationBuckets))}
		m[key] = s
	}
	for i, bound := range defaultDurationBuckets {
		if value <= bound {
			s.counts[i]++
		}
	}
	s.sum += value
	s.total++
}

func (r *Registry) inFlightGauge(surface string) *atomic.Int64 {
	surface = sanitizeSurface(surface)
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.inFlight[surface]
	if g == nil {
		g = &atomic.Int64{}
		r.inFlight[surface] = g
	}
	return g
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Flush() {
	if f, ok := sr.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (sr *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := sr.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

// InstrumentHTTP wraps an HTTP handler with low-cardinality request, duration, and in-flight metrics.
// Streaming SSE connections are tracked in-flight and counted without skewing request latency histograms.
func (r *Registry) InstrumentHTTP(surface string, next http.Handler) http.Handler {
	if r == nil || next == nil {
		return next
	}
	surface = sanitizeSurface(surface)
	inflight := r.inFlightGauge(surface)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		route := NormalizeRoute(surface, req.URL.Path)
		isStream := route == "/api/v1/events/stream" || (route == "/mcp" && req.Method == http.MethodGet)
		inflight.Add(1)
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			inflight.Add(-1)
			r.ObserveHTTPRequest(surface, req.Method, route, rec.status, time.Since(start), !isStream)
		}()
		next.ServeHTTP(rec, req)
	})
}

// NormalizeRoute collapses high-cardinality path segments into bounded Prometheus route labels.
func NormalizeRoute(surface, path string) string {
	p := strings.TrimSpace(path)
	if p == "" || p == "/" {
		return "/"
	}
	if p == "/healthz" || p == "/readyz" || p == "/metrics" || p == "/mcp" {
		return p
	}
	if strings.HasPrefix(p, "/.well-known/") {
		return "/.well-known"
	}
	if surface == "share" {
		if strings.HasPrefix(p, "/s/") || p == "/s" {
			return "/share"
		}
		return "/other"
	}
	if surface == "sandbox" {
		if strings.HasPrefix(p, "/sbx/") || strings.HasPrefix(p, "/a/") {
			return "/sandbox"
		}
		return "/other"
	}
	if p == "/api/v1/events/stream" {
		return p
	}
	if strings.HasPrefix(p, "/api/v1/") {
		rest := strings.TrimPrefix(p, "/api/v1/")
		seg := rest
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			seg = rest[:idx]
		}
		switch seg {
		case "auth", "spaces", "nodes", "artifacts", "canvas", "search",
			"lifecycle", "mcp", "oauth", "shares", "publish", "secrets",
			"sync", "storage", "media", "blobs", "portability", "export", "import", "comments":
			return "/api/v1/" + seg
		default:
			return "/api/v1/other"
		}
	}
	if strings.HasPrefix(p, "/assets/") || p == "/favicon.svg" || p == "/favicon.ico" || p == "/site.webmanifest" || strings.HasPrefix(p, "/icon-") || p == "/apple-touch-icon.png" {
		return "/assets"
	}
	if strings.HasPrefix(p, "/w/") || p == "/login" || p == "/setup" {
		return "/spa"
	}
	return "/other"
}

func sanitizeSurface(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "app", "share", "sandbox", "ops":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return "app"
	}
}

func normalizeMethod(m string) string {
	switch strings.ToUpper(strings.TrimSpace(m)) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return strings.ToUpper(strings.TrimSpace(m))
	default:
		return "OTHER"
	}
}

func formatStatusClass(code int) string {
	switch {
	case code >= 200 && code < 300:
		return "2xx"
	case code >= 300 && code < 400:
		return "3xx"
	case code >= 400 && code < 500:
		return "4xx"
	case code >= 500 && code < 600:
		return "5xx"
	default:
		return "other"
	}
}

func formatLabels(labels []string) string {
	if len(labels) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	for i := 0; i+1 < len(labels); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(labels[i])
		b.WriteString(`="`)
		b.WriteString(escapeLabel(labels[i+1]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

func escapeLabel(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return r.Replace(s)
}

func boolGauge(v bool) int {
	if v {
		return 1
	}
	return 0
}

// RenderOpenMetrics serializes all registered metrics in Prometheus text exposition format.
func (r *Registry) RenderOpenMetrics() string {
	return r.RenderOpenMetricsWithSnapshot(nil)
}

// RenderOpenMetricsWithSnapshot serializes all registered metrics plus optional scrape-time readiness and domain gauges.
func (r *Registry) RenderOpenMetricsWithSnapshot(snap *ScrapeSnapshot) string {
	var b strings.Builder
	b.WriteString("# HELP budde_up Whether the Budde Workspace server is up.\n")
	b.WriteString("# TYPE budde_up gauge\n")
	b.WriteString("budde_up 1\n")

	if r == nil {
		return b.String()
	}

	r.mu.Lock()
	ver := r.version
	startUnix := float64(r.startTime.UnixNano()) / 1e9

	countersSnap := make(map[string]map[string]uint64, len(r.counters))
	for famName, series := range r.counters {
		cp := make(map[string]uint64, len(series))
		for k, v := range series {
			cp[k] = v
		}
		countersSnap[famName] = cp
	}

	httpDurSnap := cloneHistograms(r.httpDuration)
	mcpDurSnap := cloneHistograms(r.mcpDuration)

	inFlightSnap := make(map[string]int64, len(r.inFlight))
	for k, g := range r.inFlight {
		inFlightSnap[k] = g.Load()
	}
	r.mu.Unlock()

	b.WriteString("# HELP budde_info Build information about Budde Workspace.\n")
	b.WriteString("# TYPE budde_info gauge\n")
	fmt.Fprintf(&b, "budde_info{version=\"%s\"} 1\n", escapeLabel(ver))

	b.WriteString("# HELP budde_start_time_seconds Start time of the Budde Workspace process since unix epoch in seconds.\n")
	b.WriteString("# TYPE budde_start_time_seconds gauge\n")
	fmt.Fprintf(&b, "budde_start_time_seconds %.3f\n", startUnix)

	if snap != nil && snap.HasReadiness {
		b.WriteString("# HELP budde_ready Whether Budde Workspace passes readiness checks (1=ready, 0=not ready).\n")
		b.WriteString("# TYPE budde_ready gauge\n")
		fmt.Fprintf(&b, "budde_ready %d\n", boolGauge(snap.Ready))

		b.WriteString("# HELP budde_db_up Whether PostgreSQL responds to readiness ping (1=up, 0=down).\n")
		b.WriteString("# TYPE budde_db_up gauge\n")
		fmt.Fprintf(&b, "budde_db_up %d\n", boolGauge(snap.DBUp))

		b.WriteString("# HELP budde_blob_store_up Whether local blob storage root is accessible (1=up, 0=down).\n")
		b.WriteString("# TYPE budde_blob_store_up gauge\n")
		fmt.Fprintf(&b, "budde_blob_store_up %d\n", boolGauge(snap.BlobStoreUp))
	}

	if snap != nil && snap.HasDBPool {
		b.WriteString("# HELP budde_db_pool_acquired_conns Currently acquired PostgreSQL pool connections.\n")
		b.WriteString("# TYPE budde_db_pool_acquired_conns gauge\n")
		fmt.Fprintf(&b, "budde_db_pool_acquired_conns %d\n", snap.DBPoolAcquired)

		b.WriteString("# HELP budde_db_pool_idle_conns Currently idle PostgreSQL pool connections.\n")
		b.WriteString("# TYPE budde_db_pool_idle_conns gauge\n")
		fmt.Fprintf(&b, "budde_db_pool_idle_conns %d\n", snap.DBPoolIdle)

		b.WriteString("# HELP budde_db_pool_total_conns Total open PostgreSQL pool connections.\n")
		b.WriteString("# TYPE budde_db_pool_total_conns gauge\n")
		fmt.Fprintf(&b, "budde_db_pool_total_conns %d\n", snap.DBPoolTotal)

		b.WriteString("# HELP budde_db_pool_max_conns Maximum configured PostgreSQL pool connections.\n")
		b.WriteString("# TYPE budde_db_pool_max_conns gauge\n")
		fmt.Fprintf(&b, "budde_db_pool_max_conns %d\n", snap.DBPoolMax)
	}

	if snap != nil && snap.HasDomain {
		b.WriteString("# HELP budde_spaces_active_total Number of non-trashed spaces.\n")
		b.WriteString("# TYPE budde_spaces_active_total gauge\n")
		fmt.Fprintf(&b, "budde_spaces_active_total %d\n", snap.SpacesActive)

		b.WriteString("# HELP budde_nodes_active_total Number of active documents grouped by node kind.\n")
		b.WriteString("# TYPE budde_nodes_active_total gauge\n")
		fmt.Fprintf(&b, "budde_nodes_active_total{kind=\"markdown\"} %d\n", snap.NodesMarkdown)
		fmt.Fprintf(&b, "budde_nodes_active_total{kind=\"html_artifact\"} %d\n", snap.NodesHTMLArtifact)

		b.WriteString("# HELP budde_nodes_sealed_total Number of active end-to-end encrypted sealed notes.\n")
		b.WriteString("# TYPE budde_nodes_sealed_total gauge\n")
		fmt.Fprintf(&b, "budde_nodes_sealed_total %d\n", snap.NodesSealed)

		b.WriteString("# HELP budde_media_blobs_active_total Number of active stored media blobs.\n")
		b.WriteString("# TYPE budde_media_blobs_active_total gauge\n")
		fmt.Fprintf(&b, "budde_media_blobs_active_total %d\n", snap.MediaBlobsActive)

		b.WriteString("# HELP budde_media_blobs_active_bytes Total bytes of active stored media blobs.\n")
		b.WriteString("# TYPE budde_media_blobs_active_bytes gauge\n")
		fmt.Fprintf(&b, "budde_media_blobs_active_bytes %d\n", snap.MediaBlobsBytes)

		b.WriteString("# HELP budde_sync_targets_enabled_total Number of enabled storage/sync policies.\n")
		b.WriteString("# TYPE budde_sync_targets_enabled_total gauge\n")
		fmt.Fprintf(&b, "budde_sync_targets_enabled_total %d\n", snap.SyncTargetsEnabled)

		b.WriteString("# HELP budde_sync_targets_degraded_total Number of enabled storage/sync policies in degraded or auth_error state.\n")
		b.WriteString("# TYPE budde_sync_targets_degraded_total gauge\n")
		fmt.Fprintf(&b, "budde_sync_targets_degraded_total %d\n", snap.SyncTargetsDegraded)

		b.WriteString("# HELP budde_sync_last_run_success Whether all enabled sync targets succeeded on their latest finished run (1=ok, 0=failed).\n")
		b.WriteString("# TYPE budde_sync_last_run_success gauge\n")
		fmt.Fprintf(&b, "budde_sync_last_run_success %d\n", snap.SyncLastRunSuccess)

		b.WriteString("# HELP budde_sync_last_success_timestamp_seconds Unix timestamp of the most recent successful sync/snapshot run.\n")
		b.WriteString("# TYPE budde_sync_last_success_timestamp_seconds gauge\n")
		fmt.Fprintf(&b, "budde_sync_last_success_timestamp_seconds %.0f\n", snap.SyncLastSuccessUnix)

		b.WriteString("# HELP budde_sync_runs_failed_24h Number of failed or partial_failed sync runs in the last 24 hours.\n")
		b.WriteString("# TYPE budde_sync_runs_failed_24h gauge\n")
		fmt.Fprintf(&b, "budde_sync_runs_failed_24h %d\n", snap.SyncRunsFailed24h)
	}

	// In-flight HTTP requests
	b.WriteString("# HELP budde_http_in_flight_requests Current number of in-flight HTTP requests per surface.\n")
	b.WriteString("# TYPE budde_http_in_flight_requests gauge\n")
	surfaces := make([]string, 0, len(inFlightSnap))
	for s := range inFlightSnap {
		surfaces = append(surfaces, s)
	}
	sort.Strings(surfaces)
	for _, s := range surfaces {
		fmt.Fprintf(&b, "budde_http_in_flight_requests{surface=\"%s\"} %d\n", escapeLabel(s), inFlightSnap[s])
	}

	// Counters (sorted by family, then labels)
	famNames := make([]string, 0, len(countersSnap))
	for name := range countersSnap {
		famNames = append(famNames, name)
	}
	sort.Strings(famNames)
	for _, name := range famNames {
		fmt.Fprintf(&b, "# TYPE %s counter\n", name)
		series := countersSnap[name]
		labelKeys := make([]string, 0, len(series))
		for k := range series {
			labelKeys = append(labelKeys, k)
		}
		sort.Strings(labelKeys)
		for _, lk := range labelKeys {
			fmt.Fprintf(&b, "%s%s %d\n", name, lk, series[lk])
		}
	}

	// Histograms
	writeHistogramFamily(&b, "http_request_duration_seconds", "HTTP request latency in seconds per surface.", "surface", httpDurSnap)
	writeHistogramFamily(&b, "budde_mcp_tool_duration_seconds", "MCP tools/call execution latency in seconds.", "tool", mcpDurSnap)

	// Go runtime telemetry (zero external dependency)
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	b.WriteString("# HELP go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())

	b.WriteString("# HELP go_memstats_alloc_bytes Number of bytes allocated and still in use.\n")
	b.WriteString("# TYPE go_memstats_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_alloc_bytes %d\n", ms.Alloc)

	b.WriteString("# HELP go_memstats_heap_inuse_bytes Number of heap bytes that are in use.\n")
	b.WriteString("# TYPE go_memstats_heap_inuse_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_heap_inuse_bytes %d\n", ms.HeapInuse)

	b.WriteString("# HELP go_memstats_sys_bytes Number of bytes obtained from system.\n")
	b.WriteString("# TYPE go_memstats_sys_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_sys_bytes %d\n", ms.Sys)

	b.WriteString("# HELP go_gc_cycles_total Total number of completed GC cycles.\n")
	b.WriteString("# TYPE go_gc_cycles_total counter\n")
	fmt.Fprintf(&b, "go_gc_cycles_total %d\n", ms.NumGC)

	return b.String()
}

func cloneHistograms(src map[string]*histogramSeries) map[string]*histogramSeries {
	out := make(map[string]*histogramSeries, len(src))
	for k, s := range src {
		cp := make([]uint64, len(s.counts))
		copy(cp, s.counts)
		out[k] = &histogramSeries{counts: cp, sum: s.sum, total: s.total}
	}
	return out
}

func writeHistogramFamily(b *strings.Builder, name, help, labelKey string, data map[string]*histogramSeries) {
	if len(data) == 0 {
		return
	}
	fmt.Fprintf(b, "# HELP %s %s\n", name, help)
	fmt.Fprintf(b, "# TYPE %s histogram\n", name)
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s := data[k]
		ek := escapeLabel(k)
		for i, bound := range defaultDurationBuckets {
			le := strconv.FormatFloat(bound, 'f', -1, 64)
			fmt.Fprintf(b, "%s_bucket{%s=\"%s\",le=\"%s\"} %d\n", name, labelKey, ek, le, s.counts[i])
		}
		fmt.Fprintf(b, "%s_bucket{%s=\"%s\",le=\"+Inf\"} %d\n", name, labelKey, ek, s.total)
		fmt.Fprintf(b, "%s_sum{%s=\"%s\"} %.6f\n", name, labelKey, ek, s.sum)
		fmt.Fprintf(b, "%s_count{%s=\"%s\"} %d\n", name, labelKey, ek, s.total)
	}
}
