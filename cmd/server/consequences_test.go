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
}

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
	f.calls = append(f.calls, "Pulse")
	return nil
}
func (f *fakeActuator) Tens(i float64, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "Tens")
	return nil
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
	wireConsequences(d, g, act)
	return d, g, act
}

// fire invokes the hardware callback exactly as the director would.
func fire(g *safety.SafetyGuardianAgent, m actuator, c game.Consequence, a game.ConsequenceAction) bool {
	return hardwareAction(g, m)(c, a)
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

	if ok := fire(g, act, c, action(game.TypePleasureBurst, 0.4, 500)); !ok {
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
	if ok := fire(g, act, c, action(game.TypeTensShock, 0.4, 500)); ok {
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

	for _, bad := range []float64{10.0, 1.5, -0.1} {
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

	if ok := fire(g, act, c, action(game.TypeGameUnlock, 0.3, 100)); ok {
		t.Error("a non-hardware consequence reported that hardware ran")
	}
	if got := act.touched(); len(got) != 0 {
		t.Errorf("a non-hardware consequence touched the machine: %v", got)
	}
}
