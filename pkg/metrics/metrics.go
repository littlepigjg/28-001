package metrics

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Counter struct {
	name   string
	help   string
	value  int64
	labels map[string]string
}

func NewCounter(name, help string) *Counter {
	return &Counter{
		name:   name,
		help:   help,
		labels: make(map[string]string),
	}
}

func (c *Counter) Inc() {
	atomic.AddInt64(&c.value, 1)
}

func (c *Counter) Add(delta int64) {
	atomic.AddInt64(&c.value, delta)
}

func (c *Counter) Value() int64 {
	return atomic.LoadInt64(&c.value)
}

func (c *Counter) Name() string {
	return c.name
}

func (c *Counter) Help() string {
	return c.help
}

type Gauge struct {
	name   string
	help   string
	value  int64
	labels map[string]string
}

func NewGauge(name, help string) *Gauge {
	return &Gauge{
		name:   name,
		help:   help,
		labels: make(map[string]string),
	}
}

func (g *Gauge) Set(value int64) {
	atomic.StoreInt64(&g.value, value)
}

func (g *Gauge) Inc() {
	atomic.AddInt64(&g.value, 1)
}

func (g *Gauge) Dec() {
	atomic.AddInt64(&g.value, -1)
}

func (g *Gauge) Add(delta int64) {
	atomic.AddInt64(&g.value, delta)
}

func (g *Gauge) Sub(delta int64) {
	atomic.AddInt64(&g.value, -delta)
}

func (g *Gauge) Value() int64 {
	return atomic.LoadInt64(&g.value)
}

func (g *Gauge) Name() string {
	return g.name
}

func (g *Gauge) Help() string {
	return g.help
}

type Histogram struct {
	name    string
	help    string
	mu      sync.Mutex
	buckets map[float64]int64
	count   int64
	sum     float64
	labels  map[string]string
}

func NewHistogram(name, help string, buckets []float64) *Histogram {
	h := &Histogram{
		name:    name,
		help:    help,
		buckets: make(map[float64]int64),
		labels:  make(map[string]string),
	}
	for _, b := range buckets {
		h.buckets[b] = 0
	}
	return h
}

func DefaultBuckets() []float64 {
	return []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}
}

func (h *Histogram) Observe(value float64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.sum += value
	atomic.AddInt64(&h.count, 1)

	for bound := range h.buckets {
		if value <= bound {
			h.buckets[bound]++
		}
	}
}

func (h *Histogram) Count() int64 {
	return atomic.LoadInt64(&h.count)
}

func (h *Histogram) Sum() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sum
}

func (h *Histogram) Mean() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.count == 0 {
		return 0
	}
	return h.sum / float64(h.count)
}

func (h *Histogram) Percentile(p float64) float64 {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.count == 0 {
		return 0
	}

	sorted := make([]float64, 0, len(h.buckets))
	for k := range h.buckets {
		sorted = append(sorted, k)
	}
	sort.Float64s(sorted)

	target := int64(float64(h.count) * p / 100)
	var cumulative int64
	for _, bound := range sorted {
		cumulative += h.buckets[bound]
		if cumulative >= target {
			return bound
		}
	}

	return sorted[len(sorted)-1]
}

func (h *Histogram) Name() string {
	return h.name
}

func (h *Histogram) Help() string {
	return h.help
}

type Metrics struct {
	mu        sync.RWMutex
	counters  map[string]*Counter
	gauges    map[string]*Gauge
	histograms map[string]*Histogram
	requests  *Counter
	errors    *Counter
	duration  *Histogram
	startTime time.Time
	endpoints map[string]*endpointMetrics
}

type endpointMetrics struct {
	path     string
	method   string
	count    int64
	errors   int64
	totalMs  float64
	lastTime time.Time
}

func NewMetrics() *Metrics {
	m := &Metrics{
		counters:   make(map[string]*Counter),
		gauges:     make(map[string]*Gauge),
		histograms: make(map[string]*Histogram),
		requests:   NewCounter("requests_total", "Total number of requests"),
		errors:     NewCounter("errors_total", "Total number of errors"),
		duration:   NewHistogram("request_duration_seconds", "Request duration in seconds", DefaultBuckets()),
		startTime:  time.Now(),
		endpoints:  make(map[string]*endpointMetrics),
	}
	return m
}

func (m *Metrics) Counter(name, help string) *Counter {
	m.mu.Lock()
	defer m.mu.Unlock()

	if c, ok := m.counters[name]; ok {
		return c
	}
	c := NewCounter(name, help)
	m.counters[name] = c
	return c
}

func (m *Metrics) Gauge(name, help string) *Gauge {
	m.mu.Lock()
	defer m.mu.Unlock()

	if g, ok := m.gauges[name]; ok {
		return g
	}
	g := NewGauge(name, help)
	m.gauges[name] = g
	return g
}

func (m *Metrics) Histogram(name, help string, buckets []float64) *Histogram {
	m.mu.Lock()
	defer m.mu.Unlock()

	if h, ok := m.histograms[name]; ok {
		return h
	}
	if buckets == nil {
		buckets = DefaultBuckets()
	}
	h := NewHistogram(name, help, buckets)
	m.histograms[name] = h
	return h
}

func (m *Metrics) RecordRequest(method, path string, duration time.Duration, statusCode int) {
	m.requests.Inc()
	m.duration.Observe(duration.Seconds())

	key := method + " " + path

	m.mu.Lock()
	em, exists := m.endpoints[key]
	if !exists {
		em = &endpointMetrics{
			path:   path,
			method: method,
		}
		m.endpoints[key] = em
	}
	em.count++
	em.totalMs += float64(duration.Milliseconds())
	em.lastTime = time.Now()
	if statusCode >= 400 {
		em.errors++
		m.errors.Inc()
	}
	m.mu.Unlock()
}

func (m *Metrics) RequestCount() int64 {
	return m.requests.Value()
}

func (m *Metrics) ErrorCount() int64 {
	return m.errors.Value()
}

func (m *Metrics) ErrorRate() float64 {
	req := m.requests.Value()
	if req == 0 {
		return 0
	}
	return float64(m.errors.Value()) / float64(req) * 100
}

func (m *Metrics) Uptime() time.Duration {
	return time.Since(m.startTime)
}

type MetricsSnapshot struct {
	Uptime       string                     `json:"uptime"`
	Requests     int64                      `json:"requests_total"`
	Errors       int64                      `json:"errors_total"`
	ErrorRate    float64                    `json:"error_rate_percent"`
	RequestMean  float64                    `json:"request_duration_mean_ms"`
	RequestP50   float64                    `json:"request_duration_p50_ms"`
	RequestP99   float64                    `json:"request_duration_p99_ms"`
	Endpoints    []EndpointSnapshot         `json:"endpoints"`
	CustomMetrics map[string]interface{}    `json:"custom_metrics"`
}

type EndpointSnapshot struct {
	Method    string  `json:"method"`
	Path      string  `json:"path"`
	Count     int64   `json:"count"`
	Errors    int64   `json:"errors"`
	AvgMs     float64 `json:"avg_ms"`
	LastTime  string  `json:"last_time"`
	ErrorRate float64 `json:"error_rate_percent"`
}

func (m *Metrics) Snapshot() MetricsSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	endpoints := make([]EndpointSnapshot, 0, len(m.endpoints))
	for _, em := range m.endpoints {
		avgMs := 0.0
		if em.count > 0 {
			avgMs = em.totalMs / float64(em.count)
		}
		errRate := 0.0
		if em.count > 0 {
			errRate = float64(em.errors) / float64(em.count) * 100
		}
		endpoints = append(endpoints, EndpointSnapshot{
			Method:    em.method,
			Path:      em.path,
			Count:     em.count,
			Errors:    em.errors,
			AvgMs:     avgMs,
			LastTime:  em.lastTime.Format(time.RFC3339),
			ErrorRate: errRate,
		})
	}

	sort.Slice(endpoints, func(i, j int) bool {
		if endpoints[i].Method == endpoints[j].Method {
			return endpoints[i].Path < endpoints[j].Path
		}
		return endpoints[i].Method < endpoints[j].Method
	})

	custom := make(map[string]interface{})
	for name, c := range m.counters {
		custom[name] = c.Value()
	}
	for name, g := range m.gauges {
		custom[name] = g.Value()
	}

	return MetricsSnapshot{
		Uptime:        m.Uptime().String(),
		Requests:      m.requests.Value(),
		Errors:        m.errors.Value(),
		ErrorRate:     m.ErrorRate(),
		RequestMean:   m.duration.Mean() * 1000,
		RequestP50:    m.duration.Percentile(50) * 1000,
		RequestP99:    m.duration.Percentile(99) * 1000,
		Endpoints:     endpoints,
		CustomMetrics: custom,
	}
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	snapshot := m.Snapshot()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")

	if err := json.NewEncoder(w).Encode(snapshot); err != nil {
		http.Error(w, "Failed to encode metrics", http.StatusInternalServerError)
		return
	}
}

type MetricsMiddleware struct {
	metrics *Metrics
}

func NewMetricsMiddleware(m *Metrics) *MetricsMiddleware {
	return &MetricsMiddleware{metrics: m}
}

func (mm *MetricsMiddleware) Wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next(wrapped, r)
		duration := time.Since(start)

		path := normalizePath(r.URL.Path)
		mm.metrics.RecordRequest(r.Method, path, duration, wrapped.statusCode)
	}
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func normalizePath(path string) string {
	parts := strings.Split(path, "/")
	normalized := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		if len(p) > 0 && p[0] == '{' && p[len(p)-1] == '}' {
			normalized = append(normalized, ":"+p[1:len(p)-1])
		} else if isNumeric(p) {
			normalized = append(normalized, ":id")
		} else {
			normalized = append(normalized, p)
		}
	}
	if len(normalized) == 0 {
		return "/"
	}
	return "/" + strings.Join(normalized, "/")
}

func isNumeric(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
