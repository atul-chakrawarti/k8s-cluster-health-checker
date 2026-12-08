// Command healthchecker monitors a Kubernetes cluster, exposes its health as
// Prometheus metrics and can optionally fix common pod problems.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/healthcheck"
	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/selfheal"
)

type options struct {
	kubeconfig  string
	metricsAddr string
	interval    time.Duration
	check       healthcheck.Config

	selfHeal bool
	heal     selfheal.Config
}

func parseFlags() options {
	defaults := selfheal.DefaultConfig()

	var (
		o                 options
		restartThreshold  int
		healRestarts      int
		excludeNamespaces string
	)

	flag.StringVar(&o.kubeconfig, "kubeconfig", "", "path to a kubeconfig file; empty uses KUBECONFIG, ~/.kube/config or in-cluster config")
	flag.StringVar(&o.check.Namespace, "namespace", "", "limit pod checks to one namespace; empty checks all namespaces")
	flag.DurationVar(&o.interval, "interval", 30*time.Second, "time between health checks")
	flag.StringVar(&o.metricsAddr, "metrics-addr", ":8080", "address to serve /metrics, /actions, /healthz and /readyz on")
	flag.IntVar(&restartThreshold, "restart-threshold", 5, "flag containers that restarted this many times (0 disables)")
	flag.DurationVar(&o.check.PendingTimeout, "pending-timeout", 5*time.Minute, "flag pods pending for longer than this (0 disables)")

	flag.BoolVar(&o.selfHeal, "self-heal", false, "enable self-healing of evicted and crash-looping pods")
	flag.BoolVar(&o.heal.DryRun, "dry-run", true, "with --self-heal, only record what would be done; set --dry-run=false to act")
	flag.StringVar(&excludeNamespaces, "heal-exclude-namespaces", strings.Join(defaults.ExcludeNamespaces, ","), "comma-separated namespaces self-healing never touches")
	flag.IntVar(&o.heal.MaxActionsPerCycle, "heal-max-actions", defaults.MaxActionsPerCycle, "maximum self-healing actions per health check")
	flag.IntVar(&healRestarts, "heal-max-restarts-per-hour", defaults.MaxRestartsPerHour, "maximum pod evictions per workload per hour")
	flag.DurationVar(&o.heal.FailedPodTTL, "heal-evicted-ttl", defaults.FailedPodTTL, "keep evicted pods this long before cleaning them up")
	crashMin := flag.Int("heal-crashloop-min-restarts", int(defaults.CrashLoopMinRestarts), "restarts a crash-looping container needs before its pod is evicted")
	flag.Parse()

	o.check.RestartThreshold = int32(restartThreshold)
	o.heal.MaxRestartsPerHour = healRestarts
	o.heal.CrashLoopMinRestarts = int32(*crashMin)
	for _, ns := range strings.Split(excludeNamespaces, ",") {
		if ns = strings.TrimSpace(ns); ns != "" {
			o.heal.ExcludeNamespaces = append(o.heal.ExcludeNamespaces, ns)
		}
	}
	return o
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(parseFlags(), log); err != nil {
		log.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(o options, log *slog.Logger) error {
	client, err := newClient(o.kubeconfig)
	if err != nil {
		return fmt.Errorf("creating kubernetes client: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	metrics := healthcheck.NewMetrics()
	checker := healthcheck.NewChecker(client, o.check, metrics, log)

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !checker.Ready() {
			http.Error(w, "no health check has completed yet", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	if o.selfHeal {
		audit := selfheal.NewAuditLog(200)
		healer := selfheal.NewHealer(client, o.heal, audit, selfheal.NewMetrics(metrics.Registry), log)
		checker.OnReport(healer.Heal)
		mux.Handle("/actions", audit)

		if o.heal.DryRun {
			log.Info("self-healing enabled in dry-run mode: actions are recorded but not applied")
		} else {
			log.Warn("self-healing is LIVE: evicted pods will be deleted and crash-looping pods evicted")
		}
	}

	srv := &http.Server{
		Addr:              o.metricsAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go checker.Run(ctx, o.interval)

	serverErr := make(chan error, 1)
	go func() {
		log.Info("serving metrics", "addr", o.metricsAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("metrics server: %w", err)
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// newClient builds a client from an explicit kubeconfig, the default kubeconfig
// locations, or the in-cluster service account, in that order.
func newClient(kubeconfig string) (kubernetes.Interface, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = kubeconfig

	restCfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		rules, &clientcmd.ConfigOverrides{},
	).ClientConfig()
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(restCfg)
}
