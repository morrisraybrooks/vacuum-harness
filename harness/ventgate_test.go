package harness

import (
	"testing"
	"time"
)

func TestTheShellCannotVentWhileTheInsertIsEngaged(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 40)
	if g.MayVentShell(t0.Add(5 * time.Second)) {
		t.Error("vent allowed with the insert at 40 mmHg")
	}
}

func TestOneSampleAtZeroIsNotEnough(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	if g.MayVentShell(t0) {
		t.Error("a single zero reading unlatched the vent")
	}
}

func TestAFullSecondAtZeroOpensTheGate(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(InsertZeroHold), 0)
	if !g.MayVentShell(t0.Add(InsertZeroHold)) {
		t.Error("a full second at zero did not open the gate")
	}
}

func TestJustUnderASecondIsStillClosed(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	at := t0.Add(InsertZeroHold - time.Millisecond)
	g.Sample(at, 0)
	if g.MayVentShell(at) {
		t.Error("gate opened early")
	}
}

// REVIEW FOCUS 3. A bounce across zero restarts the hold.
//
// RULING 2026-12-25: the plan wrote this bounce as 0.4 mmHg while also
// setting insertZeroMmHg to 0.5, so 0.4 counts as VENTED and the sequence
// was not a bounce at all — the hold ran straight through it and the gate
// opened. 5.0 is used instead: unambiguously engaged, which is what the
// test is for. A bounce value below the threshold would make this test pass
// vacuously whatever the implementation did.
func TestABounceAcrossZeroRestartsTheHold(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(600*time.Millisecond), 5.0)
	g.Sample(t0.Add(700*time.Millisecond), 0)
	at := t0.Add(1100 * time.Millisecond)
	g.Sample(at, 0)
	if g.MayVentShell(at) {
		t.Error("accumulated across a bounce; the hold must restart")
	}
}

func TestEngagingAgainClosesAnOpenGate(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(InsertZeroHold), 0)
	g.Sample(t0.Add(2*time.Second), 35)
	if g.MayVentShell(t0.Add(2 * time.Second)) {
		t.Error("gate stayed open after the insert re-engaged")
	}
}

func TestAGateNeverSampledIsClosed(t *testing.T) {
	if NewVentGate().MayVentShell(time.Unix(0, 0)) {
		t.Error("an unsampled gate must be closed, not open")
	}
}

// AND A READING INSIDE THE NOISE BAND IS NOT A BOUNCE. The threshold exists
// because a real sensor at atmosphere wanders; a hold that restarted on
// every count of noise would never complete, and the cup could never come
// off. This pins the other side of the same decision.
func TestNoiseInsideTheBandDoesNotRestartTheHold(t *testing.T) {
	g, t0 := NewVentGate(), time.Unix(0, 0)
	g.Sample(t0, 0)
	g.Sample(t0.Add(600*time.Millisecond), insertZeroMmHg-0.1)
	at := t0.Add(InsertZeroHold)
	g.Sample(at, 0)
	if !g.MayVentShell(at) {
		t.Error("a reading inside the noise band restarted the hold; the cup could never come off")
	}
}
