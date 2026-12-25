package main

import (
	"path/filepath"
	"testing"

	"github.com/morris/vacuum-agents/knowledge"
)

// NOTHING IN THIS SYSTEM REMEMBERED ANYTHING.
//
// knowledge/graph.go is the only file in the repo that touches SQLite, and
// its only caller was the abandoned root main.go. cmd/server registers all
// eight agents and serves the whole /api/v1 surface, and every session it
// ran vanished when the process exited.
//
// THE RECORDER MUST DEGRADE, NEVER DIE. go-sqlite3 needs cgo, and a
// cross-compiled arm64 binary defaults to CGO_ENABLED=0: it links clean and
// then fails at runtime with "requires cgo to work. This is a stub". A Pi
// build that cannot persist must still run the machine — the session is the
// point, the history is not — so an unavailable graph is a recorder that
// says so and keeps going.

func TestARecorderWithNoGraphIsHarmless(t *testing.T) {
	var r *recorder // nothing opened: the cgo-stub case, and the disabled case

	if r.Available() {
		t.Error("a recorder with no graph reported itself available")
	}
	// None of these may panic.
	r.SessionStarted("s-1", map[string]interface{}{"game": "denial"})
	r.SessionEnded("s-1")
	r.Event("safety", "veto", nil)
	r.Close()
}

func TestARecorderStoresASessionAndItsEnd(t *testing.T) {
	r := testRecorder(t)
	if !r.Available() {
		t.Fatal("the recorder opened but reports unavailable")
	}

	r.SessionStarted("s-7", map[string]interface{}{"game": "orgasm_control"})
	r.SessionEnded("s-7")

	n, ok := r.kg.GetNode("s-7")
	if !ok {
		t.Fatal("the session was not stored")
	}
	if n.Data["game"] != "orgasm_control" {
		t.Errorf("the game was not stored with the session: %v", n.Data)
	}
	if _, ended := n.Data["endedAt"]; !ended {
		t.Error("the session carries no end time")
	}
}

func TestARecorderStoresEvents(t *testing.T) {
	r := testRecorder(t)

	r.Event("safety", "guardian_veto", map[string]interface{}{"level": 0.95})

	evs, err := r.kg.GetEventsByCategory("safety", 10)
	if err != nil {
		t.Fatalf("GetEventsByCategory: %v", err)
	}
	if len(evs) != 1 {
		t.Fatalf("stored %d events, want 1", len(evs))
	}
	if evs[0].Name != "guardian_veto" {
		t.Errorf("event name = %q", evs[0].Name)
	}
}

// A SESSION THAT WAS NEVER STARTED MUST NOT TAKE THE SERVER DOWN. EndSession
// returns an error for an unknown id, and the recorder's job is to log that,
// not to propagate it into the request path.
func TestEndingAnUnknownSessionDoesNotPanic(t *testing.T) {
	r := testRecorder(t)
	r.SessionEnded("never-started") // must simply be logged
}

func testRecorder(t *testing.T) *recorder {
	t.Helper()
	kg, err := knowledge.NewKnowledgeGraph(
		knowledge.DefaultKnowledgeGraphConfig(filepath.Join(t.TempDir(), "k.db")))
	if err != nil {
		t.Skipf("no usable SQLite here (cgo?): %v", err)
	}
	r := &recorder{kg: kg}
	t.Cleanup(r.Close)
	return r
}
