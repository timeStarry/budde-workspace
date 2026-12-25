package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Registry stores low-cardinality Prometheus/OpenMetrics counters for /metrics.
type Registry struct {
	mu       sync.Mutex
	counters map[string]uint64
}

// NewRegistry constructs an empty metric registry.
func NewRegistry() *Registry {
	return &Registry{
		counters: make(map[string]uint64),
	}
}

// Inc increments a metric counter by 1 with pre-validated low-cardinality labels.
func (r *Registry) Inc(name string, labels ...string) {
	if r == nil {
		return
	}
	key := formatKey(name, labels)
	r.mu.Lock()
	r.counters[key]++
	r.mu.Unlock()
}

// Add increments a metric counter by delta.
func (r *Registry) Add(name string, delta uint64, labels ...string) {
	if r == nil {
		return
	}
	key := formatKey(name, labels)
	r.mu.Lock()
	r.counters[key] += delta
	r.mu.Unlock()
}

func formatKey(name string, labels []string) string {
	if len(labels) < 2 {
		return name
	}
	var b strings.Builder
	b.WriteString(name)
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

// RenderOpenMetrics serializes all registered counters in text exposition format.
func (r *Registry) RenderOpenMetrics() string {
	var b strings.Builder
	b.WriteString("# HELP budde_up Whether the Budde Workspace server is up.\n")
	b.WriteString("# TYPE budde_up gauge\n")
	b.WriteString("budde_up 1\n")
	if r == nil {
		return b.String()
	}
	r.mu.Lock()
	keys := make([]string, 0, len(r.counters))
	snap := make(map[string]uint64, len(r.counters))
	for k, v := range r.counters {
		keys = append(keys, k)
		snap[k] = v
	}
	r.mu.Unlock()
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %d\n", k, snap[k])
	}
	return b.String()
}
