package selfheal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuditLogKeepsNewestFirstAndCapsSize(t *testing.T) {
	a := NewAuditLog(3)
	for i := 1; i <= 5; i++ {
		a.Add(Action{Pod: fmt.Sprintf("p%d", i)})
	}

	got := a.Recent()
	want := []string{"p5", "p4", "p3"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i, pod := range want {
		if got[i].Pod != pod {
			t.Errorf("entry %d = %s, want %s", i, got[i].Pod, pod)
		}
	}
}

func TestAuditLogRecentReturnsACopy(t *testing.T) {
	a := NewAuditLog(5)
	a.Add(Action{Pod: "x"})

	a.Recent()[0].Pod = "changed"

	if a.Recent()[0].Pod != "x" {
		t.Error("modifying the returned slice must not change the log")
	}
}

func TestAuditLogServeHTTP(t *testing.T) {
	a := NewAuditLog(10)
	a.Add(Action{Pod: "web-1", Namespace: "shop", Type: ActionEvictPod, Result: ResultDryRun})

	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/actions", nil))

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type = %q", ct)
	}
	var body struct {
		Actions []Action `json:"actions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(body.Actions) != 1 || body.Actions[0].Pod != "web-1" || body.Actions[0].Result != ResultDryRun {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestAuditLogDefaultSize(t *testing.T) {
	a := NewAuditLog(0)
	for i := 0; i < 300; i++ {
		a.Add(Action{})
	}
	if n := len(a.Recent()); n != 200 {
		t.Errorf("default size kept %d entries, want 200", n)
	}
}
