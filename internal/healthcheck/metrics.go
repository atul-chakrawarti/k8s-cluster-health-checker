package healthcheck

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Metrics exposes the health check results to Prometheus.
type Metrics struct {
	// Registry holds every collector; serve it with promhttp.HandlerFor.
	Registry *prometheus.Registry

	nodes       *prometheus.GaugeVec
	pods        *prometheus.GaugeVec
	issues      *prometheus.GaugeVec
	lastCheck   prometheus.Gauge
	checkErrors prometheus.Counter
}

// NewMetrics creates a Metrics set with its own registry.
func NewMetrics() *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		nodes: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "k8s_health_nodes",
			Help: "Number of cluster nodes by readiness status.",
		}, []string{"status"}),
		pods: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "k8s_health_pods",
			Help: "Number of pods by phase.",
		}, []string{"phase"}),
		issues: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "k8s_health_issues",
			Help: "Number of open health issues by kind and severity.",
		}, []string{"kind", "severity"}),
		lastCheck: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "k8s_health_last_check_timestamp_seconds",
			Help: "Unix time of the last successful health check.",
		}),
		checkErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "k8s_health_check_errors_total",
			Help: "Total number of health checks that failed to complete.",
		}),
	}

	m.Registry.MustRegister(
		m.nodes, m.pods, m.issues, m.lastCheck, m.checkErrors,
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Update replaces the exported values with those from a new Report.
func (m *Metrics) Update(r Report) {
	m.nodes.Reset()
	m.pods.Reset()
	m.issues.Reset()

	m.nodes.WithLabelValues("ready").Set(float64(r.NodesReady))
	m.nodes.WithLabelValues("not_ready").Set(float64(r.NodesTotal - r.NodesReady))

	for phase, n := range r.PodsByPhase {
		m.pods.WithLabelValues(phase).Set(float64(n))
	}

	type key struct {
		kind     Kind
		severity Severity
	}
	counts := make(map[key]int)
	for _, is := range r.Issues {
		counts[key{is.Kind, is.Severity}]++
	}
	for k, n := range counts {
		m.issues.WithLabelValues(string(k.kind), string(k.severity)).Set(float64(n))
	}

	m.lastCheck.Set(float64(r.CheckedAt.Unix()))
}

// IncErrors records a health check that failed to complete.
func (m *Metrics) IncErrors() {
	m.checkErrors.Inc()
}
