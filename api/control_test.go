package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
)

// newTestServerWithGameDirector builds a Server wired to a real, started
// GameDirector.
func newTestServerWithGameDirector(t *testing.T) *Server {
	t.Helper()

	bus := core.NewMessageBus(core.MessageBusConfig{BufferSize: 32})
	t.Cleanup(bus.Stop)

	orch := core.NewOrchestrator(bus, core.OrchestratorConfig{})
	gd := game.NewGameDirector()
	if err := orch.RegisterAgent(gd); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}
	// Initialize the agent directly, as cmd/server/main.go does.
	// Orchestrator.Initialize cannot be used here: it buckets agents by
	// GetPriority() and only walks CRITICAL/HIGH/MEDIUM/LOW, while a freshly
	// constructed agent reports "UNKNOWN". Such an agent is skipped and
	// Initialize still returns nil. See the ledger.
	cfg := core.DefaultAgentConfig(gd.GetID(), gd.GetName(), gd.GetDescription())
	if err := gd.Initialize(cfg); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := orch.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	t.Cleanup(func() { _ = orch.StopAll() })

	s := NewServer(0)
	s.SetOrchestrator(orch)
	return s
}

func TestSessionReportsNoActiveGame(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	if body["active"] != false {
		t.Errorf("active = %v, want false — polling for state must not be an error case", body["active"])
	}
}

func TestSessionWithoutOrchestratorIsServiceUnavailable(t *testing.T) {
	s := NewServer(0) // no orchestrator set
	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d, want 503", rec.Code)
	}
}
