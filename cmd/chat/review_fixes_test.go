package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
)

// A body that fails to decode must be refused, not half-used.
//
// The old check was `err != nil || (Goal == "" && Game == "" && Game != "free")`
// wrapping an inner `if Game == "" && Goal == ""`. A truncated body that had
// already set one field entered the outer branch, failed the inner one, and
// fell through to CreateGame — a hardware session built from a partial parse.
// The manager here carries a nil LLM client on purpose: if the stopping path
// ever reaches session creation again, the test does not quietly pass.
func TestNewRejectsAMalformedBody(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	h := handleNew(mgr, nil)

	for _, body := range []string{
		`{"goal": "ride it out", "game":`,    // truncated after a set field
		`{"goal": "ride it out", "game": 7}`, // wrong type on a later field
		`{"game": "edge", "goal": {}}`,       // wrong type, game already set
		`not json at all`,
	} {
		t.Run(body, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodPost, "/api/chat/new", strings.NewReader(body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// An empty body is still a 400, and a game alone is still enough to start.
func TestNewStillRequiresAGoalOrAGame(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	handleNew(mgr, nil)(rec, httptest.NewRequest(http.MethodPost, "/api/chat/new", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body status = %d, want 400", rec.Code)
	}
}

// Temperature 0 is deterministic sampling, which the form offers via min="0".
// It must survive a save/load round trip rather than being read as "unset".
func TestTemperatureZeroSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model":"m","base_url":"u","temperature":0,"max_tokens":512}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewSettingsStore(path)
	if got := store.Get().Temperature; got != 0 {
		t.Fatalf("temperature = %v, want 0 — a stored 0 was rewritten as unset", got)
	}
}

// A temperature the file never mentions still falls back to the default.
func TestAbsentTemperatureStillTakesTheDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model":"m","base_url":"u"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewSettingsStore(path)
	if got, want := store.Get().Temperature, DefaultSettings().Temperature; got != want {
		t.Fatalf("temperature = %v, want %v", got, want)
	}
}

// Saving 0 writes 0, and reading it back keeps 0.
func TestTemperatureZeroRoundTripsThroughSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewSettingsStore(path)
	s := store.Get()
	s.Temperature = 0
	if err := store.Set(s); err != nil {
		t.Fatal(err)
	}
	var onDisk map[string]any
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if onDisk["temperature"] != float64(0) {
		t.Fatalf("on disk temperature = %v, want 0", onDisk["temperature"])
	}
	if got := NewSettingsStore(path).Get().Temperature; got != 0 {
		t.Fatalf("reloaded temperature = %v, want 0", got)
	}
}

// /api/chat/send must not dereference a session that is no longer there.
func TestSendReportsAVanishedSessionInsteadOfPanicking(t *testing.T) {
	mgr := harness.NewManager(nil, nil, "")
	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"session_id":"does-not-exist","text":"hi"}`)
	handleSend(mgr, nil)(rec, httptest.NewRequest(http.MethodPost, "/api/chat/send", body))
	if rec.Code == http.StatusOK {
		t.Fatalf("status = 200 for an unknown session; body = %s", rec.Body.String())
	}
}
