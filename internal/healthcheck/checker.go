package healthcheck

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Config controls what the Checker looks at.
type Config struct {
	// Namespace limits pod checks to one namespace. Empty means all namespaces.
	Namespace string
	// RestartThreshold flags containers that restarted this many times.
	RestartThreshold int32
	// PendingTimeout flags pods stuck in Pending for longer than this.
	PendingTimeout time.Duration
}

// Checker runs health checks against a cluster.
type Checker struct {
	client  kubernetes.Interface
	cfg     Config
	metrics *Metrics
	log     *slog.Logger
	now     func() time.Time
	ready   atomic.Bool

	handlers []func(context.Context, Report)
}

// NewChecker creates a Checker. metrics may be nil.
func NewChecker(client kubernetes.Interface, cfg Config, metrics *Metrics, log *slog.Logger) *Checker {
	return &Checker{
		client:  client,
		cfg:     cfg,
		metrics: metrics,
		log:     log,
		now:     time.Now,
	}
}

// OnReport registers a function that Run calls after every successful health
// check. Register handlers before calling Run.
func (c *Checker) OnReport(fn func(context.Context, Report)) {
	c.handlers = append(c.handlers, fn)
}

// Ready reports whether at least one health check has completed.
func (c *Checker) Ready() bool {
	return c.ready.Load()
}

// CheckOnce lists nodes and pods and returns a Report of what it found.
func (c *Checker) CheckOnce(ctx context.Context) (Report, error) {
	nodes, err := c.client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return Report{}, fmt.Errorf("listing nodes: %w", err)
	}
	pods, err := c.client.CoreV1().Pods(c.cfg.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return Report{}, fmt.Errorf("listing pods: %w", err)
	}

	now := c.now()
	ready, nodeIssues := CheckNodes(nodes.Items)
	byPhase, podIssues := CheckPods(pods.Items, PodOptions{
		RestartThreshold: c.cfg.RestartThreshold,
		PendingTimeout:   c.cfg.PendingTimeout,
	}, now)

	report := Report{
		CheckedAt:   now,
		NodesTotal:  len(nodes.Items),
		NodesReady:  ready,
		PodsByPhase: byPhase,
		Issues:      append(nodeIssues, podIssues...),
	}

	if c.metrics != nil {
		c.metrics.Update(report)
	}
	c.ready.Store(true)
	return report, nil
}

// Run checks the cluster immediately and then every interval until ctx ends.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	c.runOnce(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.runOnce(ctx)
		}
	}
}

func (c *Checker) runOnce(ctx context.Context) {
	report, err := c.CheckOnce(ctx)
	if err != nil {
		c.log.Error("health check failed", "error", err)
		if c.metrics != nil {
			c.metrics.IncErrors()
		}
		return
	}

	c.log.Info("health check complete",
		"nodes", report.NodesTotal,
		"nodes_ready", report.NodesReady,
		"issues", len(report.Issues),
	)
	for _, is := range report.Issues {
		c.log.Warn("issue found",
			"kind", is.Kind,
			"severity", is.Severity,
			"namespace", is.Namespace,
			"name", is.Name,
			"message", is.Message,
		)
	}

	for _, handle := range c.handlers {
		handle(ctx, report)
	}
}
