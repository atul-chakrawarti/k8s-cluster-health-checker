package selfheal

import (
	"encoding/json"
	"net/http"
	"sync"
)

// AuditLog keeps the most recent actions in memory and serves them as JSON.
// Every action is also written to the structured log by the Healer.
type AuditLog struct {
	mu    sync.Mutex
	max   int
	items []Action
}

// NewAuditLog creates a log that keeps at most max entries.
func NewAuditLog(max int) *AuditLog {
	if max <= 0 {
		max = 200
	}
	return &AuditLog{max: max}
}

// Add records an action, dropping the oldest entry when the log is full.
func (a *AuditLog) Add(act Action) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.items = append(a.items, act)
	if len(a.items) > a.max {
		a.items = a.items[len(a.items)-a.max:]
	}
}

// Recent returns a copy of the logged actions, newest first.
func (a *AuditLog) Recent() []Action {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]Action, len(a.items))
	for i, act := range a.items {
		out[len(a.items)-1-i] = act
	}
	return out
}

// ServeHTTP writes the recent actions as JSON, so a dashboard can show them.
func (a *AuditLog) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"actions": a.Recent()})
}
