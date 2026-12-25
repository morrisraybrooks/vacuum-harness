package harness

import "testing"

// THE PAGE THIS MACHINE IS PLAYED ON HAD NO STOP BUTTON AND NO PAUSE.
//
// The dashboard served by cmd/server has START, PAUSE and END, a live
// intensity scale and a safety panel. The chat console — the page actually
// used — had "Start session" and "Send", and the only way to halt it was to
// type the word "stop" into the chat box, mid-session, by someone with low
// vision who is not in a state to be typing carefully.
//
// Pause is a gate beside the goal gate and the rest gate, and it obeys the
// same rule they had to be taught: it refuses stimulation and never, ever
// blocks coming down.

func TestPausingRefusesStimulation(t *testing.T) {
	s := pauseSession(t)
	s.Pause()

	if !s.Paused() {
		t.Fatal("the session does not report itself paused")
	}

	res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.6, "duration_ms": 3000.0}})
	if res.OK {
		t.Error("a pulse ran while the session was paused")
	}
}

// PAUSE NEVER BLOCKS COMING DOWN. A pause that can refuse the vent is a
// pause that holds the machine up, which is the opposite of what the button
// is for.
func TestPauseNeverBlocksComingDown(t *testing.T) {
	s := pauseSession(t)
	s.Pause()

	for _, a := range []Action{
		{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.0}},
		{Type: ActionEndSession},
	} {
		if res := s.execCapped(a); !res.OK {
			t.Errorf("%s was refused while paused: %s", a.Type, res.Detail)
		}
	}
}

// PAUSING DRIVES THE MACHINE DOWN AT ONCE. Refusing the next action is not
// enough: between turns nothing new is requested, so a pause that only
// refuses would leave the current level standing until the Operator
// happened to speak again.
func TestPausingDrivesTheLevelToZero(t *testing.T) {
	s := pauseSession(t)
	s.execCapped(Action{Type: ActionSetIntensity,
		Params: map[string]interface{}{"level": 0.5}})

	s.Pause()

	log := s.exec.(*LogExecutor).Log()
	last := log[len(log)-1]
	if last.Action.Type != ActionSetIntensity || num(last.Action.Params, "level") != 0 {
		t.Errorf("pausing did not drive the level to zero; last action was %s %v",
			last.Action.Type, last.Action.Params)
	}
}

// AND RESUMING LETS IT RUN AGAIN.
func TestResumingAllowsStimulationAgain(t *testing.T) {
	s := pauseSession(t)
	s.Pause()
	s.Resume()

	if s.Paused() {
		t.Fatal("still paused after resuming")
	}
	if res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.4, "duration_ms": 2000.0}}); !res.OK {
		t.Errorf("a pulse was refused after resuming: %s", res.Detail)
	}
}

// A STOPPED SESSION IS NOT UNPAUSED BY RESUME. Resume is for a pause, never
// a way back from the safeword.
func TestResumeDoesNotReviveAStoppedSession(t *testing.T) {
	s := pauseSession(t)
	s.mu.Lock()
	s.done = true
	s.mu.Unlock()

	s.Resume()

	if !s.Done() {
		t.Error("resume revived a session that had been stopped")
	}
}

func pauseSession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	return NewGameSession("p", "play", free, nil, NewLogExecutor(50), "")
}
