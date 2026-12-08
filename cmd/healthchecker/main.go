// Command healthchecker monitors a Kubernetes cluster and exposes its health
// as Prometheus metrics.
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
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/healthcheck"
)

func main() {
	var (
		kubeconfig       = flag.String("kubeconfig", "", "path to a kubeconfig file; empty uses KUBECONFIG, ~/.kube/config or in-cluster config")
		namespace        = flag.String("namespace", "", "limit pod checks to one namespace; empty checks all namespaces")
		interval         = flag.Duration("interval", 30*time.Second, "time between health checks")
		metricsAddr      = flag.String("metrics-addr", ":8080", "address to serve /metrics, /healthz and /readyz on")
		restartThreshold = flag.Int("restart-threshold", 5, "flag containers that restarted this many times (0 disables)")
		pendingTimeout   = flag.Duration("pending-timeout", 5*time.Minute, "flag pods pending for longer than this (0 disables)")
	)
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg := healthcheck.Config{
		Namespace:        *namespace,
		RestartThreshold: int32(*restartThreshold),
		PendingTimeout:   *pendingTimeout,
	}

	if err := run(*kubeconfig, *metricsAddr, *interval, cfg, log); err != nil {
		log.Error("fatal error", "error", err)
		os.Exit(1)
	}
}

func run(kubeconfig, metricsAddr string, interval time.Duration, cfg healthcheck.Config, log *slog.Logger) error {
	client, err := newClient(kubeconfig)
	if err != nil {
		return fmt.Errorf("creating kubernetes client: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	metrics := healthcheck.NewMetrics()
	checker := healthcheck.NewChecker(client, cfg, metrics, log)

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

	srv := &http.Server{
		Addr:              metricsAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go checker.Run(ctx, interval)

	serverErr := make(chan error, 1)
	go func() {
		log.Info("serving metrics", "addr", metricsAddr)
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
