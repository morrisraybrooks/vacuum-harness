package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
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

// --- Task 4: control endpoints ---

func postSession(t *testing.T, s *Server, id, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/"+id+"/"+action, r)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}

func createSession(t *testing.T, s *Server, body string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d, want 201 (body %s)", rec.Code, rec.Body)
	}
	var out struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("create body: %v (%s)", err, rec.Body)
	}
	if out.Session.ID == "" {
		t.Fatalf("create returned no session id: %s", rec.Body)
	}
	return out.Session.ID
}

const validCreateBody = `{"gameType":"edge_training","gameMode":"single_player","durationMs":600000,"targetEdges":5}`

func TestStartUnknownSessionIs404(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := postSession(t, s, "no-such-id", "start", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404", rec.Code)
	}
	// Assert the body too: mux's own route-miss is also a 404, so a typo in
	// the route template would otherwise leave this test green.
	if !strings.Contains(rec.Body.String(), "no such active session") {
		t.Errorf("body %q did not come from sessionFor; the route may not match", rec.Body.String())
	}
}

func TestCreateWithMalformedBodyIs400(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", strings.NewReader("{not json"))
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400", rec.Code)
	}
}

func TestCreateWithEmptyBodyIs400(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/session/create", nil)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400", rec.Code)
	}
}

func TestCreateThenStartThenEnd(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)

	for _, step := range []struct{ path, body string }{
		{"start", ""}, {"end", `{"outcome":"victory"}`},
	} {
		rec := postSession(t, s, id, step.path, step.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got %d, want 200 (body %s)", step.path, rec.Code, rec.Body)
		}
	}
}

// TestPauseAndResumeAfterStart is the behaviour the UI needs: the PAUSE button
// on the controller face must work on a session that was just started.
//
// It cannot pass today, and the defect is in GameDirector, not in this API:
// StartGame sets GameStateStarting (gamedirector.go:851) and the only
// assignment of GameStateRunning in the file is inside ResumeGame
// (gamedirector.go:927). Nothing transitions Starting -> Running, so
// PauseGame's `State != GameStateRunning` guard always refuses, ResumeGame's
// `State != GameStatePaused` guard always refuses, and runWarmupPhase's
// 30-second check for GameStateRunning never fires.
//
// Fixing it means deciding what warmup is for, which is a game-engine design
// decision and not this slice's to make.
func TestPauseAndResumeAfterStart(t *testing.T) {

	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)
	if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusOK {
		t.Fatalf("start: got %d", rec.Code)
	}
	if rec := postSession(t, s, id, "pause", ""); rec.Code != http.StatusOK {
		t.Fatalf("pause: got %d (body %s)", rec.Code, rec.Body)
	}
	if rec := postSession(t, s, id, "resume", ""); rec.Code != http.StatusOK {
		t.Fatalf("resume: got %d (body %s)", rec.Code, rec.Body)
	}
}

func TestStartingAnAlreadyStartedSessionIs409(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	id := createSession(t, s, validCreateBody)
	if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusOK {
		t.Fatalf("first start: got %d (body %s)", rec.Code, rec.Body)
	}
	if rec := postSession(t, s, id, "start", ""); rec.Code != http.StatusConflict {
		t.Errorf("second start: got %d, want 409 — a session must not silently double-start", rec.Code)
	}
}

// TestControlEndpointsNeverTripTheEmergencyStop is the behavioural half of
// section 4.5. The route-name check below is only a lint: it would pass
// unchanged if a handler called TriggerEmergencyStop outright. This one
// exercises every control endpoint with a real SafetyGuardian registered and
// asserts its emergency state never moves.
func TestControlEndpointsNeverTripTheEmergencyStop(t *testing.T) {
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
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
	}
	if err := orch.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	t.Cleanup(func() { _ = orch.StopAll() })

	s := NewServer(0)
	s.SetOrchestrator(orch)

	if sg.IsEmergencyStop() {
		t.Fatal("emergency stop already active before the test ran")
	}

	id := createSession(t, s, validCreateBody)
	for _, step := range []struct{ path, body string }{
		{"start", ""}, {"pause", ""}, {"resume", ""},
		{"end", `{"outcome":"victory"}`},
	} {
		postSession(t, s, id, step.path, step.body)
		if sg.IsEmergencyStop() {
			t.Fatalf("%s tripped the emergency stop; only the physical button and the e-stop binary may do that", step.path)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	s.routes().ServeHTTP(httptest.NewRecorder(), req)
	if sg.IsEmergencyStop() {
		t.Error("reading session state tripped the emergency stop")
	}
}

// TestNoControlRouteTouchesTheEmergencyStop pins ui-port-design.md section 4.5:
// the e-stop is a separate binary and the physical button is the only
// emergency control. Nothing here may be reachable over HTTP.
func TestNoControlRouteTouchesTheEmergencyStop(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	err := s.routerForTest().Walk(func(r *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		tpl, err := r.GetPathTemplate()
		if err != nil {
			return nil
		}
		low := strings.ToLower(tpl)
		if strings.Contains(low, "estop") || strings.Contains(low, "e-stop") ||
			strings.Contains(low, "emergency") {
			t.Errorf("route %q exists; the e-stop is a separate binary and must not be reachable over HTTP", tpl)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
}

// The UI needs the list of games it can offer, and a way to start one by name
// rather than reassembling a GameConfig field by field.
func TestPresetsAreListed(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/presets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
	var body struct {
		Presets []struct {
			Name  string `json:"name"`
			Label string `json:"label"`
		} `json:"presets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("not the shape the UI reads: %v", err)
	}
	if len(body.Presets) < 5 {
		t.Errorf("got %d presets, want at least the 5 real ones", len(body.Presets))
	}
	for _, p := range body.Presets {
		if p.Name == "" || p.Label == "" {
			t.Errorf("preset missing name or label: %+v", p)
		}
	}
}

func TestCreatingFromAPresetWorks(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := postJSON(t, s, "/api/v1/session/create", `{"preset":"edge_training"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201 (body %s)", rec.Code, rec.Body)
	}
	var body struct {
		Session struct {
			ID       string `json:"id"`
			GameType string `json:"gameType"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Session.GameType != "edge_training" {
		t.Errorf("gameType = %q, want edge_training", body.Session.GameType)
	}
}

func TestAnUnknownPresetIs400(t *testing.T) {
	s := newTestServerWithGameDirector(t)
	rec := postJSON(t, s, "/api/v1/session/create", `{"preset":"nope"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("got %d, want 400 for an unknown preset", rec.Code)
	}
}

func postJSON(t *testing.T, s *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}
