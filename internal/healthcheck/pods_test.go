package healthcheck

import (
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var testNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// basePod returns a healthy, ready, running pod created an hour before testNow.
func basePod(name string) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         "default",
			CreationTimestamp: metav1.NewTime(testNow.Add(-time.Hour)),
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}
}

func withWaiting(reason string, restarts int32) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{
			Name:         "app",
			RestartCount: restarts,
			State: corev1.ContainerState{
				Waiting: &corev1.ContainerStateWaiting{Reason: reason},
			},
		}}
	}
}

func TestCheckPods(t *testing.T) {
	opts := PodOptions{RestartThreshold: 5, PendingTimeout: 5 * time.Minute}

	tests := []struct {
		name   string
		mutate func(*corev1.Pod)
		want   []Kind
	}{
		{
			name:   "healthy",
			mutate: func(*corev1.Pod) {},
		},
		{
			name:   "crash loop",
			mutate: withWaiting("CrashLoopBackOff", 8),
			want:   []Kind{KindCrashLoopBackOff},
		},
		{
			name:   "image pull backoff",
			mutate: withWaiting("ImagePullBackOff", 0),
			want:   []Kind{KindImagePullBackOff},
		},
		{
			name:   "image pull error",
			mutate: withWaiting("ErrImagePull", 0),
			want:   []Kind{KindImagePullBackOff},
		},
		{
			name: "high restarts but running",
			mutate: func(p *corev1.Pod) {
				p.Status.ContainerStatuses = []corev1.ContainerStatus{{
					Name:         "app",
					RestartCount: 7,
					State:        corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
				}}
			},
			want: []Kind{KindHighRestarts},
		},
		{
			name: "evicted",
			mutate: func(p *corev1.Pod) {
				p.Status.Phase = corev1.PodFailed
				p.Status.Reason = "Evicted"
			},
			want: []Kind{KindPodEvicted},
		},
		{
			name: "failed",
			mutate: func(p *corev1.Pod) {
				p.Status.Phase = corev1.PodFailed
				p.Status.Reason = "Error"
			},
			want: []Kind{KindPodFailed},
		},
		{
			name: "succeeded job pod",
			mutate: func(p *corev1.Pod) {
				p.Status.Phase = corev1.PodSucceeded
			},
		},
		{
			name: "pending too long",
			mutate: func(p *corev1.Pod) {
				p.Status.Phase = corev1.PodPending
				p.CreationTimestamp = metav1.NewTime(testNow.Add(-10 * time.Minute))
			},
			want: []Kind{KindPodPending},
		},
		{
			name: "pending recently",
			mutate: func(p *corev1.Pod) {
				p.Status.Phase = corev1.PodPending
				p.CreationTimestamp = metav1.NewTime(testNow.Add(-time.Minute))
			},
		},
		{
			name: "running but not ready",
			mutate: func(p *corev1.Pod) {
				p.Status.Conditions = []corev1.PodCondition{
					{Type: corev1.PodReady, Status: corev1.ConditionFalse},
				}
			},
			want: []Kind{KindPodNotReady},
		},
		{
			name: "terminating pod is ignored",
			mutate: func(p *corev1.Pod) {
				now := metav1.NewTime(testNow)
				p.DeletionTimestamp = &now
				p.Status.Conditions = nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := basePod("web")
			tt.mutate(&pod)

			_, issues := CheckPods([]corev1.Pod{pod}, opts, testNow)
			if got := kindsOf(issues); !slices.Equal(got, tt.want) {
				t.Errorf("kinds = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckPodsCountsPhases(t *testing.T) {
	running := basePod("a")
	pending := basePod("b")
	pending.Status.Phase = corev1.PodPending
	pending.CreationTimestamp = metav1.NewTime(testNow)
	unknown := basePod("c")
	unknown.Status.Phase = ""

	byPhase, _ := CheckPods([]corev1.Pod{running, pending, unknown}, PodOptions{}, testNow)

	want := map[string]int{"Running": 1, "Pending": 1, "Unknown": 1}
	for phase, n := range want {
		if byPhase[phase] != n {
			t.Errorf("phase %s = %d, want %d", phase, byPhase[phase], n)
		}
	}
}

func TestCheckPodsDisabledOptions(t *testing.T) {
	pod := basePod("web")
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "app", RestartCount: 100}}

	_, issues := CheckPods([]corev1.Pod{pod}, PodOptions{}, testNow)
	if len(issues) != 0 {
		t.Errorf("expected no issues with checks disabled, got %v", kindsOf(issues))
	}
}

func TestCheckPodsIssueMetadata(t *testing.T) {
	pod := basePod("web")
	pod.Namespace = "shop"
	withWaiting("CrashLoopBackOff", 3)(&pod)

	_, issues := CheckPods([]corev1.Pod{pod}, PodOptions{}, testNow)
	if len(issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(issues))
	}
	is := issues[0]
	if is.Namespace != "shop" || is.Name != "web" || is.Severity != SeverityCritical {
		t.Errorf("unexpected issue metadata: %+v", is)
	}
}
