// Package healthcheck inspects the state of a Kubernetes cluster and reports
// problems with its nodes and pods.
package healthcheck

import "time"

// Severity describes how urgent an Issue is.
type Severity string

const (
	// SeverityWarning marks a problem that needs attention but is not an outage.
	SeverityWarning Severity = "warning"
	// SeverityCritical marks a problem that is likely affecting availability.
	SeverityCritical Severity = "critical"
)

// Kind identifies the type of problem an Issue describes.
type Kind string

// Issue kinds reported by the checker.
const (
	KindNodeNotReady           Kind = "NodeNotReady"
	KindNodeMemoryPressure     Kind = "NodeMemoryPressure"
	KindNodeDiskPressure       Kind = "NodeDiskPressure"
	KindNodePIDPressure        Kind = "NodePIDPressure"
	KindNodeNetworkUnavailable Kind = "NodeNetworkUnavailable"

	KindPodFailed        Kind = "PodFailed"
	KindPodEvicted       Kind = "PodEvicted"
	KindCrashLoopBackOff Kind = "CrashLoopBackOff"
	KindImagePullBackOff Kind = "ImagePullBackOff"
	KindHighRestarts     Kind = "HighRestarts"
	KindPodPending       Kind = "PodPendingTooLong"
	KindPodNotReady      Kind = "PodNotReady"
)

// Issue is a single problem found on a node or pod.
type Issue struct {
	Kind      Kind
	Severity  Severity
	Namespace string // empty for cluster-scoped objects such as nodes
	Name      string
	Message   string
}

// Report is the result of one health check cycle.
type Report struct {
	CheckedAt   time.Time
	NodesTotal  int
	NodesReady  int
	PodsByPhase map[string]int
	Issues      []Issue
}
