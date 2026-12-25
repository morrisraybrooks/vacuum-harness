package main

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
)

type fakeActuator struct {
	mu            sync.Mutex
	calls         []string
	vents         int
	lastIntensity float64
	lastDuration  time.Duration
}

// The outer-chamber valves are part of the actuator interface so that a
// machine which cannot work one valve at a time fails to build. These fakes
// do not exercise them; the anti-detachment tests do.
func (f *fakeActuator) SetOuterVacuumValve(open bool) error { return nil }
func (f *fakeActuator) SetOuterVentValve(open bool) error   { return nil }

func (f *fakeActuator) SafeState() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vents++
	f.calls = append(f.calls, "SafeState")
	return nil
}
func (f *fakeActuator) SetIntensity(level float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastIntensity = level
	f.calls = append(f.calls, "SetIntensity")
	return nil
}
func (f *fakeActuator) Pulse(i float64, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastIntensity = i
	f.lastDuration = d
	f.calls = append(f.calls, "Pulse")
	return nil
}
func (f *fakeActuator) Tens(i float64, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastIntensity = i
	f.lastDuration = d
	f.calls = append(f.calls, "Tens")
	return nil
}
func (f *fakeActuator) intensity() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastIntensity
}
func (f *fakeActuator) touched() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.calls...)
}

func wiredPair(t *testing.T) (*game.ConsequenceDirector, *safety.SafetyGuardianAgent, *fakeActuator) {
	t.Helper()
	d := game.NewConsequenceDirector()
	if err := d.Initialize(core.DefaultAgentConfig(d.GetID(), d.GetName(), d.GetDescription())); err != nil {
		t.Fatalf("Initialize director: %v", err)
	}
	g := safety.NewSafetyGuardianAgent()
	if err := g.Initialize(core.DefaultAgentConfig(g.GetID(), g.GetName(), g.GetDescription())); err != nil {
		t.Fatalf("Initialize guardian: %v", err)
	}
	act := &fakeActuator{}
	g.SetHardwareCallbacks(
		func() float64 { return 5.0 },
		func() float64 { return 5.0 },
		func() float64 { return 25.0 },
		func() float64 { return 0.2 },
		func() int { return 0 },
		func(r safety.EmergencyStopReason) bool { return act.SafeState() == nil },
	)
	wireConsequences(d, g, act, newIntensityLevel())
	return d, g, act
}

// fire invokes the hardware callback exactly as the director would.
func fire(g *safety.SafetyGuardianAgent, m actuator, c game.Consequence, a game.ConsequenceAction) bool {
	return hardwareAction(g, m, newIntensityLevel())(c, a)
}

func action(tp game.ConsequenceType, intensity float64, ms int64) game.ConsequenceAction {
	return game.ConsequenceAction{
		ID: "a1", Name: string(tp), Type: tp,
		Intensity: intensity, DurationMs: ms, Enabled: true,
	}
}

// An ordinary, in-limits pulse reaches the hardware.
func TestAnApprovedConsequenceReachesTheMachine(t *testing.T) {
	_, g, act := wiredPair(t)
	c := game.Consequence{ID: "c1", Name: "burst", Category: game.CategoryReward}

	if ok := fire(g, act, c, action(game.TypePleasureBurst, 40.0, 500)); !ok {
		t.Fatal("an in-limits pleasure burst was refused")
	}
	if got := act.touched(); len(got) != 1 || got[0] != "Pulse" {
		t.Fatalf("machine calls = %v, want one Pulse", got)
	}
}

// The guardian is asked every time, and its no is final.
func TestAVetoedConsequenceNeverReachesTheMachine(t *testing.T) {
	_, g, act := wiredPair(t)
	if !g.TriggerEmergencyStop(safety.EStopSafetyViolation) {
		t.Fatal("could not latch the emergency stop")
	}
	before := len(act.touched())

	c := game.Consequence{ID: "c2", Name: "shock", Category: game.CategoryPunishment}
	if ok := fire(g, act, c, action(game.TypeTensShock, 40.0, 500)); ok {
		t.Error("a consequence fired while the machine was in emergency stop")
	}
	if got := act.touched(); len(got) != before {
		t.Errorf("the machine was touched after the stop: %v", got[before:])
	}
}

// Intensity is a 0..1 fraction at the hardware. Anything outside that is
// refused here as well as by the guardian: two independent checks, because
// this number is current through tissue.
func TestAnOutOfRangeIntensityIsRefused(t *testing.T) {
	_, g, act := wiredPair(t)
	c := game.Consequence{ID: "c3", Name: "shock", Category: game.CategoryReward}

	for _, bad := range []float64{101.0, 250.0, -1.0} {
		if ok := fire(g, act, c, action(game.TypeTensShock, bad, 500)); ok {
			t.Errorf("intensity %.1f was accepted", bad)
		}
	}
	if got := act.touched(); len(got) != 0 {
		t.Errorf("the machine was touched by an out-of-range request: %v", got)
	}
}

// A type with no hardware meaning must fail closed, not quietly report
// success for something that never happened.
func TestAnUnmappedConsequenceTypeFailsClosed(t *testing.T) {
	_, g, act := wiredPair(t)
	c := game.Consequence{ID: "c4", Name: "unlock", Category: game.CategoryReward}

	if ok := fire(g, act, c, action(game.TypeGameUnlock, 30.0, 100)); ok {
		t.Error("a non-hardware consequence reported that hardware ran")
	}
	if got := act.touched(); len(got) != 0 {
		t.Errorf("a non-hardware consequence touched the machine: %v", got)
	}
}

// Intensity in the consequence library is a PERCENTAGE for the types that
// drive hardware: reward_tens_gentle is 10.0 meaning 10%, punishment_tens_
// strong is 60.0 meaning 60%. The actuator takes a 0..1 fraction. These are
// the shipped values, and they must arrive at the hardware divided by 100.
func TestLibraryPercentagesArriveAtTheHardwareAsFractions(t *testing.T) {
	cases := []struct {
		name    string
		tp      game.ConsequenceType
		percent float64
		want    float64
	}{
		{"reward_tens_gentle", game.TypeTensShock, 10.0, 0.10},
		{"reward_pleasure_burst", game.TypePleasureBurst, 20.0, 0.20},
		{"punishment_tens_mild", game.TypeTensShock, 30.0, 0.30},
		{"punishment_tens_strong", game.TypeTensShock, 60.0, 0.60},
	}
	for _, c := range cases {
		_, g, act := wiredPair(t)
		cons := game.Consequence{ID: c.name, Name: c.name, Category: game.CategoryPunishment}
		if ok := fire(g, act, cons, action(c.tp, c.percent, 500)); !ok {
			t.Errorf("%s (%.0f%%) was refused", c.name, c.percent)
			continue
		}
		if got := act.intensity(); got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("%s: hardware got %.3f, want %.3f", c.name, got, c.want)
		}
	}
}

// 100% is 1.0, which is above the 0.9 TENS ceiling, so the guardian must
// still veto it. The percentage conversion must not become a way round the
// limit.
func TestFullPowerTensIsStillVetoed(t *testing.T) {
	_, g, act := wiredPair(t)
	cons := game.Consequence{ID: "max", Name: "max", Category: game.CategoryPunishment}

	if ok := fire(g, act, cons, action(game.TypeTensShock, 100.0, 500)); ok {
		t.Error("TENS at 100% (1.0) was allowed past a 0.9 ceiling")
	}
	if got := act.touched(); len(got) != 0 {
		t.Errorf("the machine was touched at full power: %v", got)
	}
}

// 90% is exactly the ceiling and must be allowed; 91% must not.
func TestTheTensCeilingIsWhereItSays(t *testing.T) {
	cons := game.Consequence{ID: "edge", Name: "edge", Category: game.CategoryPunishment}

	_, g1, a1 := wiredPair(t)
	if ok := fire(g1, a1, cons, action(game.TypeTensShock, 90.0, 500)); !ok {
		t.Error("TENS at 90% was refused, but the ceiling is 0.9")
	}
	_, g2, a2 := wiredPair(t)
	if ok := fire(g2, a2, cons, action(game.TypeTensShock, 91.0, 500)); ok {
		t.Error("TENS at 91% was allowed past a 0.9 ceiling")
	}
}

// The shipped library, not hand-made actions. Every consequence the director
// actually loads must either reach the hardware at a sane fraction or be
// refused for a stated reason - nothing silently wrong.
func TestTheShippedLibraryFiresAtSaneLevels(t *testing.T) {
	d, g, act := wiredPair(t)

	for _, id := range []string{
		"reward_tens_gentle",
		"reward_pleasure_burst",
		"punishment_tens_mild",
		"punishment_tens_strong",
	} {
		c, ok := d.GetConsequence(id)
		if !ok {
			t.Errorf("%s is not in the shipped library", id)
			continue
		}
		if len(c.Actions) == 0 {
			t.Errorf("%s has no actions", id)
			continue
		}
		a := c.Actions[0]

		fresh := &fakeActuator{}
		if !fire(g, fresh, c, a) {
			t.Errorf("shipped consequence %s (%.0f%%) was refused", id, a.Intensity)
			continue
		}
		got := fresh.intensity()
		want := a.Intensity / 100.0
		if got < want-0.001 || got > want+0.001 {
			t.Errorf("%s: hardware got %.3f, want %.3f", id, got, want)
		}
		if got <= 0 || got > 0.9 {
			t.Errorf("%s: %.3f is outside the sane band 0..0.9", id, got)
		}
		t.Logf("%-26s %.0f%% -> %.2f at the hardware", id, a.Intensity, got)
	}
	_ = act
}
