package main

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/safety"
)

// THESE TESTS USE A REAL SafetyGuardianAgent, never a fake.
//
// The whole risk in this wiring is that it looks connected and checks
// nothing. VetAction branches on three action names only — "tens_shock",
// "intensity_increase" and "denial_extension" — while the harness emits
// "tens", "pulse" and "set_intensity". Hand it the harness's own names and
// every branch falls through and every action is approved: a guard that
// reports safe because it understood nothing. A fake vetoer cannot catch
// that, so these drive the real agent.

func realGuardian(t *testing.T) *safety.SafetyGuardianAgent {
	t.Helper()
	g := safety.NewSafetyGuardianAgent()
	if g == nil {
		t.Fatal("could not build a SafetyGuardian")
	}
	return g
}

// A TENS BURST ABOVE THE AMPLITUDE LIMIT IS REFUSED. Default
// MaxTensAmplitude is 0.9.
func TestTheRealGuardianRefusesTooMuchTens(t *testing.T) {
	v := newGuardianVetoer(realGuardian(t), func() float64 { return 0 })

	vetoed, reason := v.VetAction(harness.VetoAsk{
		Action: "tens", Intensity: 0.95, DurationMs: 2000})

	if !vetoed {
		t.Fatal("TENS at 0.95 was approved; the guardian is not seeing this action")
	}
	if !strings.Contains(strings.ToLower(reason), "tens") {
		t.Errorf("refused, but not as a TENS limit: %q", reason)
	}
}

// AND A TENS BURST INSIDE THE LIMIT IS ALLOWED, so the test above is a
// limit doing its job and not a guard that refuses everything.
func TestTheRealGuardianAllowsTensInsideTheLimit(t *testing.T) {
	v := newGuardianVetoer(realGuardian(t), func() float64 { return 0 })

	if vetoed, reason := v.VetAction(harness.VetoAsk{
		Action: "tens", Intensity: 0.5, DurationMs: 2000}); vetoed {
		t.Errorf("TENS at 0.50 was refused: %s", reason)
	}
}

// A TENS BURST LONGER THAN THE GUARDIAN ALLOWS IS REFUSED. The guardian's
// MaxDurationMs is 10000, STRICTER than the harness's own 30000ms clamp, so
// wiring it genuinely tightens what a session can do.
func TestTheRealGuardianRefusesAnOverlongTensBurst(t *testing.T) {
	v := newGuardianVetoer(realGuardian(t), func() float64 { return 0 })

	vetoed, _ := v.VetAction(harness.VetoAsk{
		Action: "tens", Intensity: 0.5, DurationMs: 30000})

	if !vetoed {
		t.Error("a 30s TENS burst was approved; the duration limit is not reached")
	}
}

// THE EMERGENCY STOP REACHES EVERY ACTION, including ones the guardian has
// no specific rule for. The stop is checked before the action branches, so
// this only holds if every action is actually put to it.
func TestTheEmergencyStopRefusesEverything(t *testing.T) {
	g := realGuardian(t)
	v := newGuardianVetoer(g, func() float64 { return 0 })

	if !g.TriggerEmergencyStop(safety.EmergencyStopReason("test")) {
		t.Fatal("could not raise the emergency stop")
	}

	for _, a := range []string{"tens", "pulse", "set_intensity", "set_pattern"} {
		if vetoed, _ := v.VetAction(harness.VetoAsk{
			Action: a, Intensity: 0.1, DurationMs: 100}); !vetoed {
			t.Errorf("%s was allowed while the machine was in emergency stop", a)
		}
	}
}

// THE INTENSITY ASKED FOR IS AN ABSOLUTE LEVEL; the guardian's
// "intensity_increase" rule is about an INCREASE and adds the number to the
// current level. Passing the absolute level as the increase would double it
// and refuse things that are fine, so the adapter sends the difference.
func TestAnAbsoluteLevelIsSentAsAnIncrease(t *testing.T) {
	g := realGuardian(t)
	// Already at 0.60; asking for 0.70 is an increase of 0.10, which is
	// well inside MaxIntensity 1.0 and must be allowed.
	v := newGuardianVetoer(g, func() float64 { return 0.60 })

	if vetoed, reason := v.VetAction(harness.VetoAsk{
		Action: "set_intensity", Intensity: 0.70}); vetoed {
		t.Errorf("raising 0.60 to 0.70 was refused: %s", reason)
	}
}

// WHEN THE SEAL LETS GO, EVERY LATER ACTION IS REFUSED.
//
// The anti-detachment monitor and the guardian are separate things, and on
// the chat path there is no message bus to carry a stop between them. If
// they are not joined directly, the monitor vents the machine and the very
// next action from the Operator drives it straight back up.
func TestADetachmentStopMakesTheGuardianRefuseEverything(t *testing.T) {
	g := realGuardian(t)
	vented := 0
	stop := chatDetachmentStop(g, func() error { vented++; return nil })

	v := newGuardianVetoer(g, nil)
	if vetoed, _ := v.VetAction(harness.VetoAsk{
		Action: "pulse", Intensity: 0.3, DurationMs: 1000}); vetoed {
		t.Fatal("actions were already refused before the seal let go")
	}

	stop("outer seal lost")

	if vented != 1 {
		t.Errorf("the machine was vented %d times, want 1", vented)
	}
	if !g.IsEmergencyStop() {
		t.Fatal("a detachment did not put the guardian into emergency stop")
	}
	for _, a := range []string{"pulse", "tens", "set_intensity"} {
		if vetoed, _ := v.VetAction(harness.VetoAsk{
			Action: a, Intensity: 0.3, DurationMs: 1000}); !vetoed {
			t.Errorf("%s was allowed after the seal let go", a)
		}
	}
}

// VENTING IS NOT CONDITIONAL ON THE GUARDIAN ACCEPTING THE STOP. The
// hardware comes first: a guardian that is already stopped, or that refuses
// the call, must not cost the vent.
func TestTheVentHappensEvenIfTheGuardianIsAlreadyStopped(t *testing.T) {
	g := realGuardian(t)
	g.TriggerEmergencyStop(safety.EmergencyStopReason("already stopped"))

	vented := 0
	chatDetachmentStop(g, func() error { vented++; return nil })("seal lost again")

	if vented != 1 {
		t.Errorf("the machine was vented %d times, want 1", vented)
	}
}
