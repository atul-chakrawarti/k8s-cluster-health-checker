package healthcheck

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
)

// problemConditions are node conditions that indicate trouble when they are True.
var problemConditions = map[corev1.NodeConditionType]struct {
	kind     Kind
	severity Severity
}{
	corev1.NodeMemoryPressure:     {KindNodeMemoryPressure, SeverityWarning},
	corev1.NodeDiskPressure:       {KindNodeDiskPressure, SeverityWarning},
	corev1.NodePIDPressure:        {KindNodePIDPressure, SeverityWarning},
	corev1.NodeNetworkUnavailable: {KindNodeNetworkUnavailable, SeverityCritical},
}

// CheckNodes returns the number of Ready nodes and any issues found.
func CheckNodes(nodes []corev1.Node) (ready int, issues []Issue) {
	for i := range nodes {
		n := &nodes[i]
		sawReady := false
		isReady := false

		for _, c := range n.Status.Conditions {
			if c.Type == corev1.NodeReady {
				sawReady = true
				if c.Status == corev1.ConditionTrue {
					isReady = true
				} else {
					issues = append(issues, Issue{
						Kind:     KindNodeNotReady,
						Severity: SeverityCritical,
						Name:     n.Name,
						Message:  fmt.Sprintf("node is not ready (status %s): %s", c.Status, c.Message),
					})
				}
				continue
			}

			if p, ok := problemConditions[c.Type]; ok && c.Status == corev1.ConditionTrue {
				issues = append(issues, Issue{
					Kind:     p.kind,
					Severity: p.severity,
					Name:     n.Name,
					Message:  fmt.Sprintf("node condition %s is true: %s", c.Type, c.Message),
				})
			}
		}

		if !sawReady {
			issues = append(issues, Issue{
				Kind:     KindNodeNotReady,
				Severity: SeverityCritical,
				Name:     n.Name,
				Message:  "node reports no Ready condition",
			})
		}
		if isReady {
			ready++
		}
	}
	return ready, issues
}
