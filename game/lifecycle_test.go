package game

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

func startedSession(t *testing.T) (*GameDirector, string) {
	t.Helper()
	d := NewGameDirector()
	if err := d.Initialize(core.DefaultAgentConfig(d.GetID(), d.GetName(), d.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = d.Stop() })

	s, err := d.CreateGame(GetGameConfigPreset("edge_training"))
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}
	if err := d.StartGame(s.ID); err != nil {
		t.Fatalf("StartGame: %v", err)
	}
	return d, s.ID
}

// StartGame set GameStateStarting, but the only assignment of GameStateRunning
// in the package was inside ResumeGame. So a started game never reached
// Running: pause and resume could never succeed, and runWarmupPhase's
// "State == Running && Phase == Warmup" check could never fire either, which
// is what shows the intent -- Starting was a transient nothing consumed.
func TestAStartedGameIsRunning(t *testing.T) {
	d, id := startedSession(t)
	s, ok := d.GetGameSnapshot(id)
	if !ok {
		t.Fatal("the session vanished after start")
	}
	if s.State != GameStateRunning {
		t.Errorf("state after start = %q, want %q", s.State, GameStateRunning)
	}
	if s.Phase != PhaseWarmup {
		t.Errorf("phase after start = %q, want %q", s.Phase, PhaseWarmup)
	}
}

func TestPauseAndResumeWorkOnAStartedGame(t *testing.T) {
	d, id := startedSession(t)

	if err := d.PauseGame(id, true); err != nil {
		t.Fatalf("PauseGame on a started game: %v", err)
	}
	if s, _ := d.GetGameSnapshot(id); s.State != GameStatePaused {
		t.Errorf("state after pause = %q, want %q", s.State, GameStatePaused)
	}

	if err := d.ResumeGame(id); err != nil {
		t.Fatalf("ResumeGame: %v", err)
	}
	if s, _ := d.GetGameSnapshot(id); s.State != GameStateRunning {
		t.Errorf("state after resume = %q, want %q", s.State, GameStateRunning)
	}
}

// The guard added in the control-endpoints slice must still refuse a second
// start now that the state it checks is actually reached.
func TestASecondStartIsStillRefused(t *testing.T) {
	d, id := startedSession(t)
	if err := d.StartGame(id); err == nil {
		t.Error("a second start was accepted")
	}
}
