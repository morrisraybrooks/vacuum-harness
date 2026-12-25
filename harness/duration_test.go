package harness

import (
	"strings"
	"testing"
)

func durSession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("d", "make me come", free, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false
	s.rampStep = 0 // this file is about duration, not the ramp
	s.mu.Unlock()
	return s
}

// NOTHING BOUNDED HOW LONG A PULSE RAN.
//
// duration_ms went straight into a time.Duration, and ActuatorMachine.Pulse
// sleeps for it with the pump held at that duty the whole time. A live run
// asked for this:
//
//	pulse map[duration_ms:999999 intensity:0.8]
//
// — sixteen and a half minutes of uninterrupted drive from one action. The
// prompt had told the model duration_ms was a "number" with no range, so it
// picked one.
func TestAPulseIsCappedInLength(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.5, "duration_ms": 999999.0}})

	if !res.OK {
		t.Fatalf("the pulse was refused rather than shortened: %q", res.Detail)
	}
	if got := num(res.Action.Params, "duration_ms"); got != maxStimulationMs {
		t.Errorf("duration_ms = %.0f, want it clamped to %.0f", got, maxStimulationMs)
	}
}

func TestATensBurstIsCappedInLength(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionTens, Params: map[string]interface{}{
		"intensity": 0.5, "duration_ms": 600000.0}})

	if got := num(res.Action.Params, "duration_ms"); got != maxStimulationMs {
		t.Errorf("duration_ms = %.0f, want it clamped to %.0f", got, maxStimulationMs)
	}
}

// SHORTENED, NEVER REFUSED. The model asked for a long pulse because it
// wanted a long pulse; giving it the longest safe one keeps the intent.
// Refusing would drop the stimulation altogether and leave the machine
// wherever it already was.
func TestAPulseWithinTheCapIsUntouched(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.5, "duration_ms": 3000.0}})

	if got := num(res.Action.Params, "duration_ms"); got != 3000 {
		t.Errorf("duration_ms = %.0f, want 3000 left alone", got)
	}
}

// A NEGATIVE DURATION IS NOT A DURATION. time.Duration takes it happily and
// Sleep returns at once, but it would also be recorded into the duty
// tracker as negative time.
func TestANegativeDurationBecomesZero(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.5, "duration_ms": -5000.0}})

	if got := num(res.Action.Params, "duration_ms"); got != 0 {
		t.Errorf("duration_ms = %.0f, want 0", got)
	}
}

// WAIT IS THE SAME HOLE. It sleeps for whatever it is given while the
// intensity already set stays set, so capping only the pulse would leave
// "wait 999999" as an exact substitute for the thing just fixed.
func TestAWaitIsCappedInLength(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionWait, Params: map[string]interface{}{
		"seconds": 100000.0}})

	if got := num(res.Action.Params, "seconds"); got != maxWaitSeconds {
		t.Errorf("seconds = %.0f, want it clamped to %.0f", got, maxWaitSeconds)
	}
}

func TestAShortWaitIsUntouched(t *testing.T) {
	s := durSession(t)

	res := s.execCapped(Action{Type: ActionWait, Params: map[string]interface{}{"seconds": 4.0}})

	if got := num(res.Action.Params, "seconds"); got != 4 {
		t.Errorf("seconds = %.0f, want 4 left alone", got)
	}
}

// AND THE MODEL IS TOLD THE BOUND. It invented 999999 because the prompt
// described duration_ms as a bare "number"; a limit it never sees is one it
// cannot respect.
func TestThePromptStatesTheDurationBound(t *testing.T) {
	s := durSession(t)
	prompt := s.systemPrompt()

	if !strings.Contains(prompt, "duration_ms") {
		t.Fatal("the prompt does not document duration_ms at all")
	}
	if !strings.Contains(prompt, "30000") {
		t.Error("the prompt does not state the maximum duration_ms")
	}
}
