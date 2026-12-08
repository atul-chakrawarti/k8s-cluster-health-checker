package selfheal

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/healthcheck"
)

// Healer fixes the pod problems found by the health checker.
//
// It only ever acts on two things:
//   - evicted pods, which it deletes once they are older than FailedPodTTL;
//   - pods stuck in CrashLoopBackOff that belong to a controller, which it
//     restarts through the eviction API.
//
// Every other issue is left alone for a human, because restarting would not help.
type Healer struct {
	client  kubernetes.Interface
	cfg     Config
	audit   *AuditLog
	metrics *Metrics
	log     *slog.Logger
	now     func() time.Time

	mu       sync.Mutex
	restarts map[string][]time.Time // owner key -> times of recent evictions
}

// NewHealer creates a Healer. audit and metrics may be nil.
func NewHealer(client kubernetes.Interface, cfg Config, audit *AuditLog, metrics *Metrics, log *slog.Logger) *Healer {
	return &Healer{
		client:   client,
		cfg:      cfg,
		audit:    audit,
		metrics:  metrics,
		log:      log,
		now:      time.Now,
		restarts: make(map[string][]time.Time),
	}
}

// Heal acts on the issues in a health check report. Its signature matches the
// handler registered with healthcheck.Checker.OnReport.
func (h *Healer) Heal(ctx context.Context, report healthcheck.Report) {
	budget := h.cfg.MaxActionsPerCycle

	for _, is := range report.Issues {
		if is.Namespace == "" || !healable(is.Kind) {
			continue
		}
		if budget <= 0 {
			h.skip(is, "cycle-limit")
			continue
		}
		if h.healPod(ctx, is) {
			budget--
		}
	}
}

func healable(k healthcheck.Kind) bool {
	return k == healthcheck.KindPodEvicted || k == healthcheck.KindCrashLoopBackOff
}

// healPod re-checks the pod and acts if it is safe to. It reports whether an
// action was attempted.
func (h *Healer) healPod(ctx context.Context, is healthcheck.Issue) bool {
	if slices.Contains(h.cfg.ExcludeNamespaces, is.Namespace) {
		h.skip(is, "namespace-excluded")
		return false
	}

	pod, err := h.client.CoreV1().Pods(is.Namespace).Get(ctx, is.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		h.skip(is, "pod-gone")
		return false
	}
	if err != nil {
		h.log.Error("could not fetch pod", "namespace", is.Namespace, "pod", is.Name, "error", err)
		return false
	}

	if pod.Annotations[SkipAnnotation] == "true" {
		h.skip(is, "opted-out")
		return false
	}
	if pod.DeletionTimestamp != nil {
		h.skip(is, "terminating")
		return false
	}

	// The report may be a few seconds old: only act if the problem is still there.
	if !stillHasIssue(pod, is.Kind, h.now()) {
		h.skip(is, "resolved")
		return false
	}

	switch is.Kind {
	case healthcheck.KindPodEvicted:
		if h.now().Sub(pod.CreationTimestamp.Time) < h.cfg.FailedPodTTL {
			h.skip(is, "ttl-not-reached")
			return false
		}
		h.apply(ctx, pod, ActionDeletePod, is.Kind)
		return true

	case healthcheck.KindCrashLoopBackOff:
		if maxRestarts(pod) < h.cfg.CrashLoopMinRestarts {
			h.skip(is, "too-few-restarts")
			return false
		}
		owner := metav1.GetControllerOf(pod)
		if owner == nil {
			// Deleting an unmanaged pod would destroy it for good.
			h.skip(is, "no-controller")
			return false
		}
		key := pod.Namespace + "/" + owner.Kind + "/" + owner.Name
		if !h.restartAllowed(key) {
			h.skip(is, "restart-budget-exhausted")
			return false
		}
		if h.apply(ctx, pod, ActionEvictPod, is.Kind) == ResultApplied {
			h.recordRestart(key)
		}
		return true
	}
	return false
}

// apply performs (or, in dry-run mode, only records) one action.
func (h *Healer) apply(ctx context.Context, pod *corev1.Pod, t ActionType, reason healthcheck.Kind) Result {
	act := Action{
		Time:      h.now(),
		Type:      t,
		Namespace: pod.Namespace,
		Pod:       pod.Name,
		Reason:    reason,
	}

	if h.cfg.DryRun {
		act.Result = ResultDryRun
	} else {
		var err error
		switch t {
		case ActionDeletePod:
			err = h.client.CoreV1().Pods(pod.Namespace).Delete(ctx, pod.Name, metav1.DeleteOptions{
				Preconditions: uidPrecondition(pod),
			})
		case ActionEvictPod:
			err = h.client.CoreV1().Pods(pod.Namespace).EvictV1(ctx, &policyv1.Eviction{
				ObjectMeta:    metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace},
				DeleteOptions: &metav1.DeleteOptions{Preconditions: uidPrecondition(pod)},
			})
		}

		switch {
		case err == nil:
			act.Result = ResultApplied
		case apierrors.IsTooManyRequests(err):
			act.Result = ResultBlocked
			act.Error = err.Error()
		default:
			act.Result = ResultFailed
			act.Error = err.Error()
		}
	}

	if h.audit != nil {
		h.audit.Add(act)
	}
	h.metrics.action(act)
	h.log.Info("self-healing action",
		"action", act.Type,
		"namespace", act.Namespace,
		"pod", act.Pod,
		"reason", act.Reason,
		"result", act.Result,
		"error", act.Error,
	)
	return act.Result
}

func (h *Healer) skip(is healthcheck.Issue, reason string) {
	h.metrics.skip(reason)
	h.log.Info("self-healing skipped",
		"kind", is.Kind,
		"namespace", is.Namespace,
		"pod", is.Name,
		"why", reason,
	)
}

func (h *Healer) restartAllowed(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	cutoff := h.now().Add(-time.Hour)
	recent := h.restarts[key][:0]
	for _, t := range h.restarts[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	h.restarts[key] = recent
	return len(recent) < h.cfg.MaxRestartsPerHour
}

func (h *Healer) recordRestart(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.restarts[key] = append(h.restarts[key], h.now())
}

// stillHasIssue re-runs the health check on a single pod.
func stillHasIssue(pod *corev1.Pod, kind healthcheck.Kind, now time.Time) bool {
	_, issues := healthcheck.CheckPods([]corev1.Pod{*pod}, healthcheck.PodOptions{}, now)
	for _, is := range issues {
		if is.Kind == kind {
			return true
		}
	}
	return false
}

func maxRestarts(pod *corev1.Pod) int32 {
	var highest int32
	for _, cs := range pod.Status.ContainerStatuses {
		highest = max(highest, cs.RestartCount)
	}
	return highest
}

// uidPrecondition makes sure the action only affects this exact pod, not a
// replacement that happens to reuse its name.
func uidPrecondition(pod *corev1.Pod) *metav1.Preconditions {
	if pod.UID == "" {
		return nil
	}
	uid := pod.UID
	return &metav1.Preconditions{UID: &uid}
}
