package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/knowledge"
)

func testMemory(t *testing.T) *chatMemory {
	t.Helper()
	m := openChatMemory(filepath.Join(t.TempDir(), "m.db"))
	if !m.Available() {
		t.Fatal("the store did not open")
	}
	t.Cleanup(func() { m.Close() })
	return m
}

// THE SESSIONS THE MACHINE IS ACTUALLY PLAYED ON ARE THE ONES WORTH
// REMEMBERING. The console is where the play happens, and it remembered
// nothing: the machine kept no record of anything it had ever done.
func TestChatMemoryRecordsASession(t *testing.T) {
	m := testMemory(t)

	m.Started("sess-1", "edge_training", "slow and mean, make me work for it")
	m.Ended("sess-1", chatOutcome{Peak: 0.7, Edges: 4, Orgasms: 1, Reason: "stop button"})

	evs, err := m.kg.GetEventsByCategory("session", 10)
	if err != nil {
		t.Fatalf("GetEventsByCategory: %v", err)
	}
	if len(evs) == 0 {
		t.Fatal("the session was not recorded")
	}
	var all string
	for _, e := range evs {
		all += e.Name + " "
	}
	if !strings.Contains(all, "ended") {
		t.Errorf("no end was recorded: %s", all)
	}
}

// RECORDED ONCE, however many paths reach the end. A session can finish by
// the STOP button, by the word "stop", or by the arc running out, and more
// than one of those can fire for the same session. A history that counts
// one session as three is worse than no history, because it reads as real.
func TestChatMemoryEndsASessionOnlyOnce(t *testing.T) {
	m := testMemory(t)
	m.Started("sess-1", "endurance", "grind me down")

	m.Ended("sess-1", chatOutcome{Peak: 0.6, Reason: "stop button"})
	m.Ended("sess-1", chatOutcome{Peak: 0.6, Reason: "typed stop"})
	m.Ended("sess-1", chatOutcome{Peak: 0.6, Reason: "arc finished"})

	evs, _ := m.kg.GetEventsByCategory("session", 50)
	ends := 0
	for _, e := range evs {
		if strings.Contains(e.Name, "ended") {
			ends++
		}
	}
	if ends != 1 {
		t.Errorf("recorded %d ends, want exactly 1", ends)
	}
}

// AND IT IS SAFE WHEN NOTHING IS WIRED. The console must play with no
// database — a store that failed to open is a reason to lose the history,
// never a reason to lose the session. Nil must not panic.
func TestChatMemoryWithoutAStoreDoesNothing(t *testing.T) {
	var m *chatMemory // nil
	m.Started("sess-1", "free", "whatever")
	m.Ended("sess-1", chatOutcome{Peak: 1.0})
	if m.Available() {
		t.Error("a nil memory claims to be available")
	}

	broken := openChatMemory("/nonexistent-dir-xyz/deep/m.db")
	broken.Started("sess-2", "free", "x")
	broken.Ended("sess-2", chatOutcome{})
	if broken.Available() {
		t.Error("a store that failed to open claims to be available")
	}
}

var _ = knowledge.KnowledgeGraphConfig{}

// A HISTORY NOTHING CAN READ IS A FILE, NOT A RECORD. Sessions were being
// written to SQLite and never read back by anything, which is the same as
// not keeping them except that it takes disk.
func TestRecentSessionsComeBackNewestFirst(t *testing.T) {
	m := testMemory(t)

	m.Started("sess-1", "edge_training", "first")
	m.Ended("sess-1", chatOutcome{Peak: 0.7, Edges: 3, Reason: "safeword", Word: "pineapple", SecondsRun: 240})
	m.Started("sess-2", "endurance", "second")
	m.Ended("sess-2", chatOutcome{Peak: 0.6, Orgasms: 1, Reason: "finished", SecondsRun: 1800})

	got := m.Recent(10)
	if len(got) != 2 {
		t.Fatalf("got %d sessions, want 2", len(got))
	}
	if got[0].ID != "sess-2" {
		t.Errorf("newest first: got %q, want sess-2", got[0].ID)
	}

	var tapped *pastSession
	for i := range got {
		if got[i].ID == "sess-1" {
			tapped = &got[i]
		}
	}
	if tapped == nil {
		t.Fatal("the safeword session is missing")
	}
	// THE WHOLE POINT: which nights you tapped out of, and at what level.
	if tapped.Reason != "safeword" {
		t.Errorf("Reason = %q, want safeword", tapped.Reason)
	}
	if tapped.Word != "pineapple" {
		t.Errorf("Word = %q, want pineapple", tapped.Word)
	}
	if tapped.Peak != 0.7 {
		t.Errorf("Peak = %v, want 0.7", tapped.Peak)
	}
	if tapped.Game != "edge_training" {
		t.Errorf("Game = %q, want edge_training", tapped.Game)
	}
	if tapped.Seconds != 240 {
		t.Errorf("Seconds = %d, want 240", tapped.Seconds)
	}
}

// A SESSION STILL RUNNING IS NOT HISTORY YET. It has no ending, so it has
// nothing to tell you; listing it with a blank reason would read like a
// session that ended for no reason.
func TestRecentSkipsSessionsThatHaveNotEnded(t *testing.T) {
	m := testMemory(t)
	m.Started("sess-1", "free", "still going")

	if got := m.Recent(10); len(got) != 0 {
		t.Errorf("got %d sessions, want 0 while it is still running", len(got))
	}
}

// AND AN EMPTY HISTORY IS EMPTY, not an error and not nil-panicking.
func TestRecentOnAnEmptyOrAbsentStore(t *testing.T) {
	m := testMemory(t)
	if got := m.Recent(10); len(got) != 0 {
		t.Errorf("a fresh store returned %d sessions", len(got))
	}
	var nilMem *chatMemory
	if got := nilMem.Recent(10); got != nil {
		t.Errorf("a nil memory returned %v", got)
	}
}
