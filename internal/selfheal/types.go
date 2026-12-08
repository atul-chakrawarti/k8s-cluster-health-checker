// Package selfheal acts on the problems reported by the healthcheck package,
// within strict safety limits, and records every action for auditing.
package selfheal

import (
	"time"

	"github.com/atul-chakrawarti/k8s-cluster-health-checker/internal/healthcheck"
)

// SkipAnnotation lets a workload opt out of self-healing when set to "true".
const SkipAnnotation = "selfheal.k8s-health/skip"

// ActionType is what the healer did, or would do in dry-run mode.
type ActionType string

const (
	// ActionDeletePod removes a pod that is finished and only taking up space.
	ActionDeletePod ActionType = "DeletePod"
	// ActionEvictPod restarts a pod through the eviction API, which respects
	// PodDisruptionBudgets.
	ActionEvictPod ActionType = "EvictPod"
)

// Result is the outcome of an action.
type Result string

const (
	ResultApplied Result = "applied"
	ResultDryRun  Result = "dry-run"
	// ResultBlocked means the API server refused, typically because a
	// PodDisruptionBudget does not allow the eviction right now.
	ResultBlocked Result = "blocked"
	ResultFailed  Result = "failed"
)

// Action is one entry in the audit log.
type Action struct {
	Time      time.Time        `json:"time"`
	Type      ActionType       `json:"type"`
	Namespace string           `json:"namespace"`
	Pod       string           `json:"pod"`
	Reason    healthcheck.Kind `json:"reason"`
	Result    Result           `json:"result"`
	Error     string           `json:"error,omitempty"`
}

// Config sets the healer's behaviour and safety limits.
type Config struct {
	// DryRun records what would be done without changing the cluster.
	DryRun bool
	// ExcludeNamespaces are never touched.
	ExcludeNamespaces []string
	// MaxActionsPerCycle caps how many pods are acted on per health check.
	MaxActionsPerCycle int
	// MaxRestartsPerHour caps evictions per owning workload (for example one
	// Deployment) so a bad release is not restarted forever.
	MaxRestartsPerHour int
	// FailedPodTTL is how long an evicted pod is kept, for debugging, before
	// it is cleaned up.
	FailedPodTTL time.Duration
	// CrashLoopMinRestarts is how many times a container must have restarted
	// before its pod is considered for eviction.
	CrashLoopMinRestarts int32
}

// DefaultConfig returns safe defaults: dry-run on, system namespaces excluded.
func DefaultConfig() Config {
	return Config{
		DryRun:               true,
		ExcludeNamespaces:    []string{"kube-system", "kube-public", "kube-node-lease"},
		MaxActionsPerCycle:   10,
		MaxRestartsPerHour:   3,
		FailedPodTTL:         10 * time.Minute,
		CrashLoopMinRestarts: 5,
	}
}
