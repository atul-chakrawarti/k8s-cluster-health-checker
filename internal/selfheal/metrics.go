package selfheal

import "github.com/prometheus/client_golang/prometheus"

// Metrics counts the healer's actions and the cases where it chose not to act.
// A nil *Metrics is valid and records nothing.
type Metrics struct {
	actions *prometheus.CounterVec
	skipped *prometheus.CounterVec
}

// NewMetrics registers the self-healing metrics with reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		actions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "k8s_selfheal_actions_total",
			Help: "Self-healing actions by type, reason and result.",
		}, []string{"action", "reason", "result"}),
		skipped: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "k8s_selfheal_skipped_total",
			Help: "Problems the healer saw but deliberately did not act on, by reason.",
		}, []string{"reason"}),
	}
	reg.MustRegister(m.actions, m.skipped)
	return m
}

func (m *Metrics) action(a Action) {
	if m == nil {
		return
	}
	m.actions.WithLabelValues(string(a.Type), string(a.Reason), string(a.Result)).Inc()
}

func (m *Metrics) skip(reason string) {
	if m == nil {
		return
	}
	m.skipped.WithLabelValues(reason).Inc()
}
