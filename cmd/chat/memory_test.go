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
// REMEMBERING. cmd/server records sessions started through its API; nobody
// starts those. The chat console is where the real play happens, and it
// remembered nothing.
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
