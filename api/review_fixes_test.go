package api

import (
	"context"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// --- Finding 1: racing a session read against a transition ---

func TestSessionReadDoesNotRaceWithTransition(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)
	h := s.routes()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/session", nil))
		}
	}()
	go func() {
		defer wg.Done()
		postSession(t, s, id, "start", "")
	}()
	wg.Wait()
}

// --- Finding 2: handleStatus / handleAgents read server state unlocked ---

func TestStatusDoesNotRaceWithStop(t *testing.T) {
	s := NewServer(0)
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	h := s.routes()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/status", nil))
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil))
		}
	}()
	go func() {
		defer wg.Done()
		_ = s.Stop(context.Background())
	}()
	wg.Wait()
}

// --- Finding 3: a same-origin POST must work. Browsers send Origin on every
// non-GET/HEAD request, same-origin included, so the kiosk would 403. ---

func TestSameOriginPostIsAllowed(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/"+id+"/start", nil)
	req.Header.Set("Origin", "http://"+req.Host)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code == http.StatusForbidden {
		t.Fatalf("same-origin POST was rejected: the kiosk page cannot press its own buttons (body %s)", rec.Body)
	}
}

// --- Finding 5: session state must not be readable by any website ---

func TestSessionIsNotWorldReadable(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got == "*" {
		t.Error("Access-Control-Allow-Origin is *, so any page the user visits can read what is running")
	}
}

// --- Finding 6: a state change must require a JSON content type ---

func TestFormContentTypePostIsRejected(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/"+id+"/start",
		strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("got %d, want 415 — a simple form POST must not be able to drive the machine", rec.Code)
	}
}

// --- Finding 7: two sessions must not run at once ---

func TestSecondConcurrentSessionIsRefused(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	first := createSession(t, s, validCreateBody)
	if rec := postSession(t, s, first, "start", ""); rec.Code != http.StatusOK {
		t.Fatalf("first start: got %d (body %s)", rec.Code, rec.Body)
	}
	second := createSession(t, s, validCreateBody)
	if rec := postSession(t, s, second, "start", ""); rec.Code != http.StatusConflict {
		t.Errorf("second session start: got %d, want 409 — the hardware must not take orders from two sessions", rec.Code)
	}
}

// --- Finding 8: a 409 must not carry a "not found" body ---

func TestStartingAnEndedSessionIsNotAContradiction(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)
	postSession(t, s, id, "start", "")
	if rec := postSession(t, s, id, "end", `{"outcome":"victory"}`); rec.Code != http.StatusOK {
		t.Fatalf("end: got %d (body %s)", rec.Code, rec.Body)
	}

	rec := postSession(t, s, id, "start", "")
	body := rec.Body.String()
	if rec.Code == http.StatusConflict && strings.Contains(body, "not found") {
		t.Errorf("409 with a not-found body is contradictory: %s", body)
	}
	if rec.Code != http.StatusConflict && rec.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404 or 409", rec.Code)
	}
}

// --- Finding 11: an unknown outcome must not be recorded ---

func TestUnknownOutcomeIsRejected(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)
	postSession(t, s, id, "start", "")

	if rec := postSession(t, s, id, "end", `{"outcome":"banana"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400 — an unknown outcome must not reach permanent stats", rec.Code)
	}
}

// I4: the down-only ceiling rule is the one guarantee in the config layer
// that exists to prevent injury, and nothing in the shipped binary ever told
// the guardian a session had started. Starting a session must set it.
func TestStartingASessionTellsTheSafetyGuardian(t *testing.T) {
	bus := core.NewMessageBus(core.MessageBusConfig{BufferSize: 32})
	t.Cleanup(bus.Stop)
	orch := core.NewOrchestrator(bus, core.OrchestratorConfig{})

	gd := game.NewGameDirector()
	sg := safety.NewSafetyGuardianAgent()
	for _, a := range []core.Agent{gd, sg} {
		if err := orch.RegisterAgent(a); err != nil {
			t.Fatalf("RegisterAgent: %v", err)
		}
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize: %v", err)
		}
	}
	if err := orch.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	t.Cleanup(func() { _ = orch.StopAll() })

	s := NewServer(0)
	s.SetOrchestrator(orch)

	if sg.IsSessionActive() {
		t.Fatal("a session was already marked active before any started")
	}

	id := createSession(t, s, validCreateBody)
	if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	if !sg.IsSessionActive() {
		t.Error("a session started and the guardian was never told; the down-only ceiling rule cannot engage")
	}

	if rec := postSession(t, s, id, "end", `{"outcome":"victory"}`); rec.Code != http.StatusOK {
		t.Fatalf("end: %d %s", rec.Code, rec.Body)
	}
	if sg.IsSessionActive() {
		t.Error("a session ended and the guardian still thinks one is running; ceilings stay locked down forever")
	}
}
