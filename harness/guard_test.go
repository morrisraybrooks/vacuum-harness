package harness

import (
	"strings"
	"testing"
	"time"
)

// THE CHAT PATH NEVER HAD THE GUARDIAN.
//
// Two comments in this package used to promise it: "not the SafetyGuardian
// (wired later)" in executor.go and "the SafetyGuardian will wrap this layer
// later" in executor_hw.go. Later never came, until this seam; both comments
// now describe the guard rather than promise it. Every protection on the chat path was
// the harness's own — the goal gate, the duration caps, the ramp limiter,
// the pressure supervisor — and the guardian agent was not among them.
// Free Play, whose ceiling is 1.00, had
// nothing but the ramp limiter's step size between the model and the pump:
// a live session climbed 0 to 0.95 in six steps inside one turn.
//
// A fake vetoer stands in for the agent here. The point of the seam is that
// the harness states what it needs and the real guardian is handed in, so
// these tests pin the wiring rather than the agent's own rules, which have
// their own tests in package safety.

type fakeVetoer struct {
	veto   bool
	reason string
	seen   []VetoAsk
}

func (f *fakeVetoer) VetAction(ask VetoAsk) (bool, string) {
	f.seen = append(f.seen, ask)
	if f.veto {
		return true, f.reason
	}
	return false, ""
}

type countingExec struct {
	calls []Action
}

func (c *countingExec) Execute(a Action) Result {
	c.calls = append(c.calls, a)
	return Result{Action: a, OK: true, At: time.Now()}
}
func (c *countingExec) Live() bool    { return false }
func (c *countingExec) Log() []Result { return nil }

// A VETOED ACTION NEVER REACHES THE MACHINE. Not softened, not retried:
// the executor underneath is never called at all.
func TestAVetoedActionNeverReachesTheMachine(t *testing.T) {
	inner := &countingExec{}
	v := &fakeVetoer{veto: true, reason: "pressure over limit"}
	g := NewGuardedExecutor(inner, v)

	res := g.Execute(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.9, "duration_ms": 5000.0}})

	if res.OK {
		t.Error("a vetoed action reported OK")
	}
	if len(inner.calls) != 0 {
		t.Errorf("the machine was driven anyway: %d call(s)", len(inner.calls))
	}
	if !strings.Contains(res.Detail, "pressure over limit") {
		t.Errorf("the guardian's reason did not reach the operator: %q", res.Detail)
	}
}

// AN ALLOWED ACTION PASSES THROUGH UNCHANGED.
func TestAnAllowedActionPassesThrough(t *testing.T) {
	inner := &countingExec{}
	g := NewGuardedExecutor(inner, &fakeVetoer{veto: false})

	res := g.Execute(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.4, "duration_ms": 3000.0}})

	if !res.OK {
		t.Errorf("an allowed action was refused: %s", res.Detail)
	}
	if len(inner.calls) != 1 {
		t.Fatalf("expected one call to the machine, got %d", len(inner.calls))
	}
	if got := num(inner.calls[0].Params, "intensity"); got != 0.4 {
		t.Errorf("the action was altered on the way through: intensity %.2f", got)
	}
}

// THE GUARD NEVER BLOCKS COMING DOWN.
//
// This is the lesson the goal gate taught twice. A veto that can refuse
// SafeState, or refuse setting the level to zero, turns a safety device into
// the thing that holds the machine up. Whatever the guardian says, going
// down is always allowed.
func TestTheGuardNeverBlocksComingDown(t *testing.T) {
	always := &fakeVetoer{veto: true, reason: "veto everything"}

	for _, a := range []Action{
		{Type: ActionEndSession},
		{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.0}},
	} {
		inner := &countingExec{}
		g := NewGuardedExecutor(inner, always)
		res := g.Execute(a)
		if !res.OK {
			t.Errorf("%s was refused by the guard: %s", a.Type, res.Detail)
		}
		if len(inner.calls) != 1 {
			t.Errorf("%s never reached the machine", a.Type)
		}
	}
}

// RAISING THE LEVEL IS STILL ASKED ABOUT, so the exemption above is for
// coming down only and cannot be used to climb.
func TestRaisingTheLevelIsStillVetted(t *testing.T) {
	inner := &countingExec{}
	v := &fakeVetoer{veto: true, reason: "too high"}
	g := NewGuardedExecutor(inner, v)

	res := g.Execute(Action{Type: ActionSetIntensity,
		Params: map[string]interface{}{"level": 0.8}})

	if res.OK {
		t.Error("setting a level of 0.80 was not vetted")
	}
	if len(inner.calls) != 0 {
		t.Error("the machine was driven despite the veto")
	}
}

// WITH NO GUARDIAN THE EXECUTOR IS UNCHANGED, so a dry run with nothing
// wired behaves exactly as it did before.
func TestWithNoVetoerEverythingPassesThrough(t *testing.T) {
	inner := &countingExec{}
	g := NewGuardedExecutor(inner, nil)

	res := g.Execute(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.5, "duration_ms": 1000.0}})

	if !res.OK || len(inner.calls) != 1 {
		t.Error("a nil vetoer changed what the executor does")
	}
}

// THE GUARDIAN IS TOLD WHAT IT NEEDS: the level and the length, not just
// the action's name. A guardian asked "pulse?" with no numbers cannot rule
// on anything.
func TestTheGuardianIsToldTheLevelAndLength(t *testing.T) {
	v := &fakeVetoer{veto: false}
	g := NewGuardedExecutor(&countingExec{}, v)

	g.Execute(Action{Type: ActionPulse, Params: map[string]interface{}{
		"intensity": 0.65, "duration_ms": 4000.0}})

	if len(v.seen) != 1 {
		t.Fatalf("the guardian was asked %d times, want 1", len(v.seen))
	}
	ask := v.seen[0]
	if ask.Intensity != 0.65 {
		t.Errorf("intensity reached the guardian as %.2f, want 0.65", ask.Intensity)
	}
	if ask.DurationMs != 4000 {
		t.Errorf("duration reached the guardian as %d, want 4000", ask.DurationMs)
	}
	if ask.Action == "" {
		t.Error("the guardian was not told which action it was ruling on")
	}
}
