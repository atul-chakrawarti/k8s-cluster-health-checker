package healthcheck

import (
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func node(name string, conds ...corev1.NodeCondition) corev1.Node {
	return corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Status:     corev1.NodeStatus{Conditions: conds},
	}
}

func cond(t corev1.NodeConditionType, s corev1.ConditionStatus) corev1.NodeCondition {
	return corev1.NodeCondition{Type: t, Status: s}
}

func kindsOf(issues []Issue) []Kind {
	kinds := make([]Kind, 0, len(issues))
	for _, is := range issues {
		kinds = append(kinds, is.Kind)
	}
	return kinds
}

func TestCheckNodes(t *testing.T) {
	tests := []struct {
		name      string
		node      corev1.Node
		wantReady int
		wantKinds []Kind
	}{
		{
			name:      "healthy node",
			node:      node("n1", cond(corev1.NodeReady, corev1.ConditionTrue), cond(corev1.NodeMemoryPressure, corev1.ConditionFalse)),
			wantReady: 1,
		},
		{
			name:      "not ready",
			node:      node("n1", cond(corev1.NodeReady, corev1.ConditionFalse)),
			wantKinds: []Kind{KindNodeNotReady},
		},
		{
			name:      "unknown status counts as not ready",
			node:      node("n1", cond(corev1.NodeReady, corev1.ConditionUnknown)),
			wantKinds: []Kind{KindNodeNotReady},
		},
		{
			name:      "no ready condition",
			node:      node("n1"),
			wantKinds: []Kind{KindNodeNotReady},
		},
		{
			name: "ready but under pressure",
			node: node("n1",
				cond(corev1.NodeReady, corev1.ConditionTrue),
				cond(corev1.NodeMemoryPressure, corev1.ConditionTrue),
				cond(corev1.NodeDiskPressure, corev1.ConditionTrue),
				cond(corev1.NodePIDPressure, corev1.ConditionTrue),
			),
			wantReady: 1,
			wantKinds: []Kind{KindNodeMemoryPressure, KindNodeDiskPressure, KindNodePIDPressure},
		},
		{
			name: "network unavailable is critical",
			node: node("n1",
				cond(corev1.NodeReady, corev1.ConditionTrue),
				cond(corev1.NodeNetworkUnavailable, corev1.ConditionTrue),
			),
			wantReady: 1,
			wantKinds: []Kind{KindNodeNetworkUnavailable},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ready, issues := CheckNodes([]corev1.Node{tt.node})
			if ready != tt.wantReady {
				t.Errorf("ready = %d, want %d", ready, tt.wantReady)
			}
			if got := kindsOf(issues); !slices.Equal(got, tt.wantKinds) {
				t.Errorf("kinds = %v, want %v", got, tt.wantKinds)
			}
		})
	}
}

func TestCheckNodesSeverity(t *testing.T) {
	_, issues := CheckNodes([]corev1.Node{
		node("n1",
			cond(corev1.NodeReady, corev1.ConditionFalse),
			cond(corev1.NodeDiskPressure, corev1.ConditionTrue),
		),
	})
	want := map[Kind]Severity{
		KindNodeNotReady:     SeverityCritical,
		KindNodeDiskPressure: SeverityWarning,
	}
	for _, is := range issues {
		if is.Severity != want[is.Kind] {
			t.Errorf("%s severity = %s, want %s", is.Kind, is.Severity, want[is.Kind])
		}
	}
}
