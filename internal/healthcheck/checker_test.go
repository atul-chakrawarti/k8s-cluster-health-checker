package healthcheck

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestCheckOnce(t *testing.T) {
	readyNode := node("worker-1", cond(corev1.NodeReady, corev1.ConditionTrue))
	downNode := node("worker-2", cond(corev1.NodeReady, corev1.ConditionFalse))

	healthy := basePod("healthy")
	crashing := basePod("crashing")
	withWaiting("CrashLoopBackOff", 9)(&crashing)

	client := fake.NewSimpleClientset( //nolint:staticcheck // NewClientset needs generated apply configurations
		&readyNode, &downNode, &healthy, &crashing,
	)

	m := NewMetrics()
	c := NewChecker(client, Config{RestartThreshold: 5, PendingTimeout: 5 * time.Minute}, m, discardLogger())
	c.now = func() time.Time { return testNow }

	if c.Ready() {
		t.Fatal("checker should not be ready before the first check")
	}

	rep, err := c.CheckOnce(context.Background())
	if err != nil {
		t.Fatalf("CheckOnce: %v", err)
	}

	if rep.NodesTotal != 2 || rep.NodesReady != 1 {
		t.Errorf("nodes total/ready = %d/%d, want 2/1", rep.NodesTotal, rep.NodesReady)
	}
	if rep.PodsByPhase["Running"] != 2 {
		t.Errorf("running pods = %d, want 2", rep.PodsByPhase["Running"])
	}

	got := kindsOf(rep.Issues)
	slices.Sort(got)
	want := []Kind{KindCrashLoopBackOff, KindNodeNotReady}
	if !slices.Equal(got, want) {
		t.Errorf("issue kinds = %v, want %v", got, want)
	}

	if !c.Ready() {
		t.Error("checker should be ready after a successful check")
	}

	if v := testutil.ToFloat64(m.nodes.WithLabelValues("not_ready")); v != 1 {
		t.Errorf("not_ready gauge = %v, want 1", v)
	}
	if v := testutil.ToFloat64(m.issues.WithLabelValues("CrashLoopBackOff", "critical")); v != 1 {
		t.Errorf("crashloop gauge = %v, want 1", v)
	}
	if v := testutil.ToFloat64(m.lastCheck); v != float64(testNow.Unix()) {
		t.Errorf("last check gauge = %v, want %v", v, testNow.Unix())
	}
}

func TestCheckOnceClearsResolvedIssues(t *testing.T) {
	crashing := basePod("crashing")
	withWaiting("CrashLoopBackOff", 9)(&crashing)
	node1 := node("worker-1", cond(corev1.NodeReady, corev1.ConditionTrue))

	client := fake.NewSimpleClientset(&node1, &crashing) //nolint:staticcheck // see above
	m := NewMetrics()
	c := NewChecker(client, Config{}, m, discardLogger())
	c.now = func() time.Time { return testNow }

	if _, err := c.CheckOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if v := testutil.ToFloat64(m.issues.WithLabelValues("CrashLoopBackOff", "critical")); v != 1 {
		t.Fatalf("gauge before fix = %v, want 1", v)
	}

	// The pod recovers.
	fixed := basePod("crashing")
	if _, err := client.CoreV1().Pods("default").Update(context.Background(), &fixed, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CheckOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	if n := testutil.CollectAndCount(m.issues); n != 0 {
		t.Errorf("expected no issue series after recovery, got %d", n)
	}
}

func TestCheckOnceListError(t *testing.T) {
	client := fake.NewSimpleClientset() //nolint:staticcheck // see above
	client.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("api server unavailable")
	})

	c := NewChecker(client, Config{}, NewMetrics(), discardLogger())
	if _, err := c.CheckOnce(context.Background()); err == nil {
		t.Fatal("expected an error when listing nodes fails")
	}
	if c.Ready() {
		t.Error("checker must not become ready after a failed check")
	}
}

func TestRunOnceCallsReportHandlers(t *testing.T) {
	crashing := basePod("crashing")
	withWaiting("CrashLoopBackOff", 9)(&crashing)
	n := node("worker-1", cond(corev1.NodeReady, corev1.ConditionTrue))

	client := fake.NewSimpleClientset(&n, &crashing) //nolint:staticcheck // see above
	c := NewChecker(client, Config{}, NewMetrics(), discardLogger())
	c.now = func() time.Time { return testNow }

	var got []Report
	c.OnReport(func(_ context.Context, r Report) { got = append(got, r) })

	c.runOnce(context.Background())

	if len(got) != 1 || len(got[0].Issues) != 1 {
		t.Fatalf("handler got %d reports, want 1 with 1 issue: %+v", len(got), got)
	}

	// A failed check must not reach the handlers.
	failing := fake.NewSimpleClientset() //nolint:staticcheck // see above
	failing.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("api server unavailable")
	})
	c2 := NewChecker(failing, Config{}, NewMetrics(), discardLogger())
	called := false
	c2.OnReport(func(context.Context, Report) { called = true })
	c2.runOnce(context.Background())
	if called {
		t.Error("handlers must not be called when the health check fails")
	}
}
