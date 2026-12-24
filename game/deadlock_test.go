package game

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

func withinTimeout(d time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

func startedDirector(t *testing.T) *ConsequenceDirector {
	t.Helper()
	d := NewConsequenceDirector()
	if err := d.Initialize(core.DefaultAgentConfig(d.GetID(), d.GetName(), d.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = d.Stop() })
	return d
}

// CancelAllConsequences holds d.mu and called the public CancelConsequence,
// which locks d.mu again. sync.Mutex is not reentrant, so cancelling
// everything hung the moment there was anything to cancel — and cancelling
// everything is what gets called when a session is being shut down.
func TestCancelAllConsequencesDoesNotDeadlock(t *testing.T) {
	d := startedDirector(t)

	// Put at least one consequence in flight; an empty map never enters the
	// loop and so never reaches the second lock.
	if _, err := d.TriggerConsequence("reward_audio_praise", "test", nil); err != nil {
		t.Fatalf("TriggerConsequence: %v", err)
	}
	if len(d.GetActiveConsequences()) == 0 {
		t.Fatal("nothing active after a trigger, so the cancel loop would not run")
	}

	if !withinTimeout(2*time.Second, func() { d.CancelAllConsequences() }) {
		t.Fatal("CancelAllConsequences did not return within 2s: it holds d.mu and CancelConsequence locks d.mu again")
	}
}

// RestartGame holds d.mu and called the public CreateGame, which locks d.mu
// again. Restarting any game hung.
func TestRestartGameDoesNotDeadlock(t *testing.T) {
	d, id := startedSession(t)

	if !withinTimeout(2*time.Second, func() { _, _ = d.RestartGame(id) }) {
		t.Fatal("RestartGame did not return within 2s: it holds d.mu and CreateGame locks d.mu again")
	}
}
