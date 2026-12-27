package handlers

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// Health and metrics, per the homelab-monitoring service contract:
// /healthz (alive), /readyz (the database answers), /metrics (RED + build
// info, Prometheus text format). All three are unauthenticated and carry no
// user data; the app is LAN-only.

// Healthz says the process is up. It touches nothing else.
func (h *Handlers) Healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"status":"ok"}`)
}

// Readyz pings the pgx pool; 503 when the database does not answer in 2s.
func (h *Handlers) Readyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.Store == nil || h.Store.Pool == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"status":"unavailable","reason":"no database"}`)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.Store.Pool.Ping(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"status":"unavailable","reason":"database unreachable"}`)
		return
	}
	fmt.Fprint(w, `{"status":"ok"}`)
}

// Metrics writes the metrics in Prometheus text format.
func (h *Handlers) Metrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(metrics.render()))
}

var latencyBuckets = []float64{0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type reqKey struct{ route, method, code string }

type histogram struct {
	buckets []uint64 // cumulative is computed on render
	sum     float64
	count   uint64
}

type metricsRegistry struct {
	mu       sync.Mutex
	requests map[reqKey]uint64
	duration map[string]*histogram // by route
}

var metrics = newMetrics()

func newMetrics() *metricsRegistry {
	return &metricsRegistry{requests: map[reqKey]uint64{}, duration: map[string]*histogram{}}
}

// observe records one finished request. route is the registered pattern (a
// bounded set), never the raw path, so labels cannot grow without limit.
func (m *metricsRegistry) observe(route, method string, status int, d time.Duration) {
	secs := d.Seconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[reqKey{route, method, fmt.Sprint(status)}]++
	h := m.duration[route]
	if h == nil {
		h = &histogram{buckets: make([]uint64, len(latencyBuckets))}
		m.duration[route] = h
	}
	for i, le := range latencyBuckets {
		if secs <= le {
			h.buckets[i]++
			break
		}
	}
	h.sum += secs
	h.count++
}

func buildVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				if len(s.Value) > 12 {
					return s.Value[:12]
				}
				return s.Value
			}
		}
	}
	return "unknown"
}

func (m *metricsRegistry) render() string {
	var b strings.Builder
	b.WriteString("# HELP kakeibo_build_info Build information; always 1.\n# TYPE kakeibo_build_info gauge\n")
	fmt.Fprintf(&b, "kakeibo_build_info{version=%q,go_version=%q} 1\n", buildVersion(), runtime.Version())

	m.mu.Lock()
	defer m.mu.Unlock()

	b.WriteString("# HELP kakeibo_http_requests_total HTTP requests by route, method and status code.\n# TYPE kakeibo_http_requests_total counter\n")
	keys := make([]reqKey, 0, len(m.requests))
	for k := range m.requests {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, c := keys[i], keys[j]
		if a.route != c.route {
			return a.route < c.route
		}
		if a.method != c.method {
			return a.method < c.method
		}
		return a.code < c.code
	})
	for _, k := range keys {
		fmt.Fprintf(&b, "kakeibo_http_requests_total{route=%q,method=%q,code=%q} %d\n", k.route, k.method, k.code, m.requests[k])
	}

	b.WriteString("# HELP kakeibo_http_request_duration_seconds Request duration by route.\n# TYPE kakeibo_http_request_duration_seconds histogram\n")
	routes := make([]string, 0, len(m.duration))
	for r := range m.duration {
		routes = append(routes, r)
	}
	sort.Strings(routes)
	for _, r := range routes {
		h := m.duration[r]
		var cum uint64
		for i, le := range latencyBuckets {
			cum += h.buckets[i]
			fmt.Fprintf(&b, "kakeibo_http_request_duration_seconds_bucket{route=%q,le=\"%g\"} %d\n", r, le, cum)
		}
		fmt.Fprintf(&b, "kakeibo_http_request_duration_seconds_bucket{route=%q,le=\"+Inf\"} %d\n", r, h.count)
		fmt.Fprintf(&b, "kakeibo_http_request_duration_seconds_sum{route=%q} %g\n", r, h.sum)
		fmt.Fprintf(&b, "kakeibo_http_request_duration_seconds_count{route=%q} %d\n", r, h.count)
	}
	return b.String()
}
