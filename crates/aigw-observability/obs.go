// Package aigwobservability provides structured logging and lightweight metrics
// for the runtime (master plan §13.3). It uses stdlib log/slog; a full
// OpenTelemetry exporter is wired in Phase 9 without changing call sites.
package aigwobservability

import (
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Logger returns a JSON structured logger writing to stderr.
func Logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// Metrics is a minimal in-process counter/latency registry (placeholder for the
// OTel meter). It records the latencies named in §13.3.
type Metrics struct {
	mu       sync.Mutex
	counters map[string]*atomic.Int64
	latency  map[string][]time.Duration
}

// NewMetrics creates an empty metric registry.
func NewMetrics() *Metrics {
	return &Metrics{counters: map[string]*atomic.Int64{}, latency: map[string][]time.Duration{}}
}

// Inc increments a named counter.
func (m *Metrics) Inc(name string) {
	m.mu.Lock()
	c, ok := m.counters[name]
	if !ok {
		c = &atomic.Int64{}
		m.counters[name] = c
	}
	m.mu.Unlock()
	c.Add(1)
}

// Observe records a latency sample.
func (m *Metrics) Observe(name string, d time.Duration) {
	m.mu.Lock()
	m.latency[name] = append(m.latency[name], d)
	m.mu.Unlock()
}

// Snapshot returns counter values and p95 latency per metric (ms).
func (m *Metrics) Snapshot() (map[string]int64, map[string]float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	counts := map[string]int64{}
	for k, v := range m.counters {
		counts[k] = v.Load()
	}
	p95 := map[string]float64{}
	for k, samples := range m.latency {
		p95[k] = percentileMS(samples, 0.95)
	}
	return counts, p95
}

func percentileMS(samples []time.Duration, q float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	// copy + insertion sort (small N); avoids importing sort for clarity.
	s := make([]time.Duration, len(samples))
	copy(s, samples)
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	idx := int(q * float64(len(s)-1))
	return float64(s[idx].Microseconds()) / 1000.0
}
