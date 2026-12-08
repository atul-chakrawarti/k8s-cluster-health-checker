package healthcheck

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// PodOptions tunes the pod checks.
type PodOptions struct {
	// RestartThreshold flags a container once its restart count reaches this
	// value. Zero disables the check.
	RestartThreshold int32
	// PendingTimeout flags a pod that has been Pending for longer than this.
	// Zero disables the check.
	PendingTimeout time.Duration
}

// CheckPods counts pods by phase and returns any issues found.
func CheckPods(pods []corev1.Pod, opts PodOptions, now time.Time) (byPhase map[string]int, issues []Issue) {
	byPhase = make(map[string]int)

	for i := range pods {
		pod := &pods[i]

		phase := string(pod.Status.Phase)
		if phase == "" {
			phase = string(corev1.PodUnknown)
		}
		byPhase[phase]++

		issues = append(issues, checkPod(pod, opts, now)...)
	}
	return byPhase, issues
}

func checkPod(pod *corev1.Pod, opts PodOptions, now time.Time) []Issue {
	newIssue := func(kind Kind, sev Severity, format string, args ...any) Issue {
		return Issue{
			Kind:      kind,
			Severity:  sev,
			Namespace: pod.Namespace,
			Name:      pod.Name,
			Message:   fmt.Sprintf(format, args...),
		}
	}

	switch pod.Status.Phase {
	case corev1.PodSucceeded:
		return nil
	case corev1.PodFailed:
		if pod.Status.Reason == "Evicted" {
			return []Issue{newIssue(KindPodEvicted, SeverityWarning, "pod was evicted: %s", pod.Status.Message)}
		}
		return []Issue{newIssue(KindPodFailed, SeverityWarning, "pod failed (%s): %s", pod.Status.Reason, pod.Status.Message)}
	}

	// A pod that is shutting down is expected to look unhealthy.
	if pod.DeletionTimestamp != nil {
		return nil
	}

	var issues []Issue

	statuses := make([]corev1.ContainerStatus, 0,
		len(pod.Status.InitContainerStatuses)+len(pod.Status.ContainerStatuses))
	statuses = append(statuses, pod.Status.InitContainerStatuses...)
	statuses = append(statuses, pod.Status.ContainerStatuses...)

	for _, cs := range statuses {
		crashLooping := false

		if w := cs.State.Waiting; w != nil {
			switch w.Reason {
			case "CrashLoopBackOff":
				crashLooping = true
				issues = append(issues, newIssue(KindCrashLoopBackOff, SeverityCritical,
					"container %s is in CrashLoopBackOff (restarts: %d)", cs.Name, cs.RestartCount))
			case "ImagePullBackOff", "ErrImagePull":
				issues = append(issues, newIssue(KindImagePullBackOff, SeverityWarning,
					"container %s cannot pull its image: %s", cs.Name, w.Message))
			}
		}

		if !crashLooping && opts.RestartThreshold > 0 && cs.RestartCount >= opts.RestartThreshold {
			issues = append(issues, newIssue(KindHighRestarts, SeverityWarning,
				"container %s has restarted %d times", cs.Name, cs.RestartCount))
		}
	}

	if pod.Status.Phase == corev1.PodPending && opts.PendingTimeout > 0 {
		age := now.Sub(pod.CreationTimestamp.Time)
		if age > opts.PendingTimeout {
			issues = append(issues, newIssue(KindPodPending, SeverityWarning,
				"pod has been pending for %s", age.Round(time.Second)))
		}
	}

	// Only report a generic readiness problem when nothing more specific was found.
	if len(issues) == 0 && pod.Status.Phase == corev1.PodRunning && !podReady(pod) {
		issues = append(issues, newIssue(KindPodNotReady, SeverityWarning, "pod is running but not ready"))
	}

	return issues
}

func podReady(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
