package knowledge

import (
	"path/filepath"
	"runtime"
	"testing"
)

// THE STORE MUST WORK IN A BINARY BUILT WITHOUT CGO.
//
// The driver was github.com/mattn/go-sqlite3, which requires cgo. A binary
// cross-compiled for the Pi defaults to CGO_ENABLED=0 — and the Makefile's
// arm64 target does not set it — so it LINKED CLEAN and then failed at
// runtime with "go-sqlite3 requires cgo to work. This is a stub", unable to
// create a single table. A machine that looks like it is saving months of
// sessions and is saving nothing.
//
// This test is the requirement, not the implementation: open a database and
// write to it. Built with CGO_ENABLED=0 it fails against any cgo driver and
// passes against a pure-Go one, which is exactly the property the Pi needs.
// Run it both ways:
//
//	CGO_ENABLED=0 go test ./knowledge/
//	CGO_ENABLED=1 go test ./knowledge/
func TestTheStoreWorksWithoutCgo(t *testing.T) {
	kg, err := NewKnowledgeGraph(
		DefaultKnowledgeGraphConfig(filepath.Join(t.TempDir(), "nocgo.db")))
	if err != nil {
		t.Fatalf("opening the store failed (cgo=%v, arch %s): %v",
			cgoEnabled, runtime.GOARCH, err)
	}
	defer kg.Close()

	if err := kg.StartSession("s-nocgo", "owner", map[string]interface{}{
		"game": "edge_training"}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if err := kg.EndSession("s-nocgo"); err != nil {
		t.Fatalf("EndSession: %v", err)
	}

	n, ok := kg.GetNode("s-nocgo")
	if !ok {
		t.Fatal("the session was not stored")
	}
	if _, ended := n.Data["endedAt"]; !ended {
		t.Errorf("the session carries no end time: %v", n.Data)
	}
}

// AND THE EVENT LOG TOO, since that is the half a session history reads.
func TestTheEventLogWorksWithoutCgo(t *testing.T) {
	kg, err := NewKnowledgeGraph(
		DefaultKnowledgeGraphConfig(filepath.Join(t.TempDir(), "ev.db")))
	if err != nil {
		t.Fatalf("opening the store failed: %v", err)
	}
	defer kg.Close()

	if err := kg.AddEvent("safety", "guardian_veto",
		map[string]interface{}{"level": 0.95}); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	evs, err := kg.GetEventsByCategory("safety", 10)
	if err != nil {
		t.Fatalf("GetEventsByCategory: %v", err)
	}
	if len(evs) != 1 {
		t.Fatalf("stored %d events, want 1", len(evs))
	}
}
