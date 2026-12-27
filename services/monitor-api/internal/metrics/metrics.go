package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Collector holds Prometheus metrics for the monitor-api service.
type Collector struct {
	Registry            *prometheus.Registry
	HTTPRequestsTotal   *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
	MonitorTargetUp     *prometheus.GaugeVec
	ActiveTargetsTotal  prometheus.Gauge
}

// New creates a dedicated Prometheus registry with all monitor-api metrics registered.
func New() *Collector {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	c := &Collector{
		Registry: reg,
		HTTPRequestsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "http_requests_total",
				Help: "Total number of HTTP requests processed by monitor-api.",
			},
			[]string{"service", "method", "path", "status"},
		),
		HTTPRequestDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "http_request_duration_seconds",
				Help:    "HTTP request latency distribution in seconds.",
				Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
			},
			[]string{"service", "method", "path"},
		),
		MonitorTargetUp: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "monitor_target_up",
				Help: "Current availability status of each monitored target (1 = UP, 0 = DOWN).",
			},
			[]string{"name", "url"},
		),
		ActiveTargetsTotal: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Name: "pulseguard_active_targets_total",
				Help: "Total number of enabled targets currently tracked by PulseGuard.",
			},
		),
	}

	reg.MustRegister(
		c.HTTPRequestsTotal,
		c.HTTPRequestDuration,
		c.MonitorTargetUp,
		c.ActiveTargetsTotal,
	)

	return c
}
