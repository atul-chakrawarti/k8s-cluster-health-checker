package selfheal

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/healthcheck"
)

var testNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func liveConfig() Config {
	c := DefaultConfig()
	c.DryRun = false
	return c
}

func newTestHealer(cfg Config, objs ...runtime.Object) (*Healer, *fake.Clientset, *AuditLog) {
	client := fake.NewSimpleClientset(objs...) //nolint:staticcheck // NewClientset needs generated apply configurations
	audit := NewAuditLog(50)
	h := NewHealer(client, cfg, audit, NewMetrics(prometheus.NewRegistry()),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return testNow }
	return h, client, audit
}

func crashLoopPod(name, ns, owner string) *corev1.Pod {
	isController := true
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         ns,
			UID:               types.UID(name + "-uid"),
			CreationTimestamp: metav1.NewTime(testNow.Add(-time.Hour)),
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:         "app",
				RestartCount: 9,
				State: corev1.ContainerState{
					Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"},
				},
			}},
		},
	}
	if owner != "" {
		pod.OwnerReferences = []metav1.OwnerReference{{
			APIVersion: "apps/v1", Kind: "ReplicaSet", Name: owner, Controller: &isController,
		}}
	}
	return pod
}

func evictedPod(name, ns string, age time.Duration) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         ns,
			UID:               types.UID(name + "-uid"),
			CreationTimestamp: metav1.NewTime(testNow.Add(-age)),
		},
		Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Evicted"},
	}
}

func issueFor(p *corev1.Pod, kind healthcheck.Kind) healthcheck.Issue {
	return healthcheck.Issue{Kind: kind, Namespace: p.Namespace, Name: p.Name}
}

func reportOf(issues ...healthcheck.Issue) healthcheck.Report {
	return healthcheck.Report{CheckedAt: testNow, Issues: issues}
}

func countActions(client *fake.Clientset, verb, subresource string) int {
	n := 0
	for _, a := range client.Actions() {
		if a.Matches(verb, "pods") && a.GetSubresource() == subresource {
			n++
		}
	}
	return n
}

func podExists(t *testing.T, client *fake.Clientset, ns, name string) bool {
	t.Helper()
	_, err := client.CoreV1().Pods(ns).Get(context.Background(), name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false
	}
	if err != nil {
		t.Fatalf("get pod: %v", err)
	}
	return true
}

func TestHealDeletesOldEvictedPod(t *testing.T) {
	pod := evictedPod("old", "shop", 30*time.Minute)
	h, client, audit := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindPodEvicted)))

	if podExists(t, client, "shop", "old") {
		t.Error("evicted pod should have been deleted")
	}
	acts := audit.Recent()
	if len(acts) != 1 || acts[0].Type != ActionDeletePod || acts[0].Result != ResultApplied {
		t.Errorf("unexpected audit log: %+v", acts)
	}
}

func TestHealKeepsRecentEvictedPod(t *testing.T) {
	pod := evictedPod("fresh", "shop", 2*time.Minute)
	h, client, audit := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindPodEvicted)))

	if !podExists(t, client, "shop", "fresh") {
		t.Error("recently evicted pod should be kept until its TTL passes")
	}
	if len(audit.Recent()) != 0 {
		t.Error("no action should be recorded")
	}
}

func TestHealEvictsCrashLoopingPod(t *testing.T) {
	pod := crashLoopPod("web-1", "shop", "web-abc")
	h, client, audit := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	if n := countActions(client, "create", "eviction"); n != 1 {
		t.Errorf("eviction calls = %d, want 1", n)
	}
	acts := audit.Recent()
	if len(acts) != 1 || acts[0].Type != ActionEvictPod || acts[0].Result != ResultApplied ||
		acts[0].Reason != healthcheck.KindCrashLoopBackOff {
		t.Errorf("unexpected audit log: %+v", acts)
	}
}

func TestHealSkipsPodWithoutController(t *testing.T) {
	pod := crashLoopPod("bare", "shop", "")
	h, client, audit := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 || len(audit.Recent()) != 0 {
		t.Error("a pod without a controller must never be evicted")
	}
}

func TestHealDryRunChangesNothing(t *testing.T) {
	crash := crashLoopPod("web-1", "shop", "web-abc")
	old := evictedPod("old", "shop", time.Hour)
	h, client, audit := newTestHealer(DefaultConfig(), crash, old) // DefaultConfig has DryRun on

	h.Heal(context.Background(), reportOf(
		issueFor(crash, healthcheck.KindCrashLoopBackOff),
		issueFor(old, healthcheck.KindPodEvicted),
	))

	if countActions(client, "create", "eviction") != 0 || countActions(client, "delete", "") != 0 {
		t.Error("dry-run must not call the eviction or delete APIs")
	}
	if !podExists(t, client, "shop", "old") {
		t.Error("dry-run must not delete pods")
	}
	acts := audit.Recent()
	if len(acts) != 2 {
		t.Fatalf("audit entries = %d, want 2", len(acts))
	}
	for _, a := range acts {
		if a.Result != ResultDryRun {
			t.Errorf("result = %s, want dry-run", a.Result)
		}
	}
}

func TestHealSkipsExcludedNamespace(t *testing.T) {
	pod := crashLoopPod("coredns-1", "kube-system", "coredns-abc")
	h, client, _ := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 {
		t.Error("pods in excluded namespaces must not be touched")
	}
}

func TestHealRespectsOptOutAnnotation(t *testing.T) {
	pod := crashLoopPod("web-1", "shop", "web-abc")
	pod.Annotations = map[string]string{SkipAnnotation: "true"}
	h, client, _ := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 {
		t.Error("opted-out pods must not be touched")
	}
}

func TestHealSkipsIssueThatIsAlreadyResolved(t *testing.T) {
	stale := crashLoopPod("web-1", "shop", "web-abc")
	healthy := crashLoopPod("web-1", "shop", "web-abc")
	healthy.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name:  "app",
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
	}}
	healthy.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	h, client, _ := newTestHealer(liveConfig(), healthy)

	h.Heal(context.Background(), reportOf(issueFor(stale, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 {
		t.Error("a pod that recovered since the report must not be evicted")
	}
}

func TestHealIgnoresMissingPod(t *testing.T) {
	ghost := crashLoopPod("ghost", "shop", "web-abc")
	h, client, audit := newTestHealer(liveConfig())

	h.Heal(context.Background(), reportOf(issueFor(ghost, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 || len(audit.Recent()) != 0 {
		t.Error("nothing should happen for a pod that no longer exists")
	}
}

func TestHealIgnoresOtherIssues(t *testing.T) {
	pod := crashLoopPod("web-1", "shop", "web-abc")
	h, client, audit := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(
		healthcheck.Issue{Kind: healthcheck.KindNodeNotReady, Name: "worker-1"},
		issueFor(pod, healthcheck.KindImagePullBackOff),
		issueFor(pod, healthcheck.KindPodFailed),
	))

	if countActions(client, "create", "eviction") != 0 || len(audit.Recent()) != 0 {
		t.Error("only evicted and crash-looping pods are healed")
	}
}

func TestHealRequiresMinimumRestarts(t *testing.T) {
	pod := crashLoopPod("web-1", "shop", "web-abc")
	pod.Status.ContainerStatuses[0].RestartCount = 2
	h, client, _ := newTestHealer(liveConfig(), pod)

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	if countActions(client, "create", "eviction") != 0 {
		t.Error("a pod below the restart minimum must not be evicted")
	}
}

func TestHealCapsActionsPerCycle(t *testing.T) {
	cfg := liveConfig()
	cfg.MaxActionsPerCycle = 2

	var objs []runtime.Object
	var issues []healthcheck.Issue
	for _, name := range []string{"a", "b", "c", "d"} {
		p := evictedPod(name, "shop", time.Hour)
		objs = append(objs, p)
		issues = append(issues, issueFor(p, healthcheck.KindPodEvicted))
	}
	h, client, _ := newTestHealer(cfg, objs...)

	h.Heal(context.Background(), reportOf(issues...))

	if n := countActions(client, "delete", ""); n != 2 {
		t.Errorf("deletes = %d, want 2", n)
	}
}

func TestHealLimitsRestartsPerWorkload(t *testing.T) {
	cfg := liveConfig()
	cfg.MaxRestartsPerHour = 1

	p1 := crashLoopPod("web-1", "shop", "web-abc")
	p2 := crashLoopPod("web-2", "shop", "web-abc") // same owner
	h, client, _ := newTestHealer(cfg, p1, p2)

	h.Heal(context.Background(), reportOf(
		issueFor(p1, healthcheck.KindCrashLoopBackOff),
		issueFor(p2, healthcheck.KindCrashLoopBackOff),
	))

	if n := countActions(client, "create", "eviction"); n != 1 {
		t.Errorf("evictions = %d, want 1 (budget is one per hour per workload)", n)
	}
}

func TestHealRestartBudgetResetsAfterAnHour(t *testing.T) {
	cfg := liveConfig()
	cfg.MaxRestartsPerHour = 1
	p1 := crashLoopPod("web-1", "shop", "web-abc")
	h, client, _ := newTestHealer(cfg, p1)

	h.Heal(context.Background(), reportOf(issueFor(p1, healthcheck.KindCrashLoopBackOff)))
	h.now = func() time.Time { return testNow.Add(61 * time.Minute) }
	h.Heal(context.Background(), reportOf(issueFor(p1, healthcheck.KindCrashLoopBackOff)))

	if n := countActions(client, "create", "eviction"); n != 2 {
		t.Errorf("evictions = %d, want 2 (budget should reset after an hour)", n)
	}
}

func TestHealReportsEvictionBlockedByBudget(t *testing.T) {
	pod := crashLoopPod("web-1", "shop", "web-abc")
	h, client, audit := newTestHealer(liveConfig(), pod)
	client.PrependReactor("create", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() == "eviction" {
			return true, nil, apierrors.NewTooManyRequests("disruption budget exceeded", 10)
		}
		return false, nil, nil
	})

	h.Heal(context.Background(), reportOf(issueFor(pod, healthcheck.KindCrashLoopBackOff)))

	acts := audit.Recent()
	if len(acts) != 1 || acts[0].Result != ResultBlocked || acts[0].Error == "" {
		t.Errorf("expected one blocked action with an error, got %+v", acts)
	}
}
