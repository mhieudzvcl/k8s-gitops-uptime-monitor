package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Collector holds Prometheus metrics emitted by probe-worker.
type Collector struct {
	Registry       *prometheus.Registry
	TargetUp       *prometheus.GaugeVec
	TargetLatency  *prometheus.GaugeVec
	SSLExpiryDays  *prometheus.GaugeVec
	ProbeRunsTotal *prometheus.CounterVec
}

// New creates a dedicated Prometheus registry for probe-worker metrics.
func New() *Collector {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	c := &Collector{
		Registry: reg,
		TargetUp: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "pulseguard_target_up",
				Help: "Whether the probed target is reachable and healthy (1 = UP, 0 = DOWN).",
			},
			[]string{"name", "url"},
		),
		TargetLatency: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "pulseguard_target_latency_ms",
				Help: "Latest HTTP probe response latency in milliseconds.",
			},
			[]string{"name", "url"},
		),
		SSLExpiryDays: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "pulseguard_target_ssl_expiry_days",
				Help: "Days remaining until the target's TLS certificate expires (-1 for non-TLS targets).",
			},
			[]string{"name", "url"},
		),
		ProbeRunsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "pulseguard_probe_runs_total",
				Help: "Total number of probe executions grouped by outcome status.",
			},
			[]string{"status"},
		),
	}

	reg.MustRegister(
		c.TargetUp,
		c.TargetLatency,
		c.SSLExpiryDays,
		c.ProbeRunsTotal,
	)

	return c
}
