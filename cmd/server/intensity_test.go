package main

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
)

func trackedPair(t *testing.T) (*game.ConsequenceDirector, *safety.SafetyGuardianAgent, *fakeActuator, *intensityLevel) {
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
	lvl := newIntensityLevel()
	wireGuardian(g, adc.NewFakeReader(), act, lvl)
	wireConsequences(d, g, act, lvl)
	return d, g, act, lvl
}

func fireT(g *safety.SafetyGuardianAgent, m actuator, lvl *intensityLevel, c game.Consequence, a game.ConsequenceAction) bool {
	return hardwareAction(g, m, lvl)(c, a)
}

func punish(name string) game.Consequence {
	return game.Consequence{ID: name, Name: name, Category: game.CategoryPunishment}
}

// intensity_increase is a RELATIVE change. Nothing tracked the current level,
// so it could not be applied: SetIntensity takes an absolute one. This is
// that level.
func TestIntensityIncreasesAccumulate(t *testing.T) {
	_, g, act, lvl := trackedPair(t)

	if got := lvl.get(); got != 0 {
		t.Fatalf("a fresh machine starts at %.2f, want 0", got)
	}

	if !fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 30.0, 0)) {
		t.Fatal("a 30%% increase from rest was refused")
	}
	if got := lvl.get(); got < 0.299 || got > 0.301 {
		t.Errorf("after +30%%, level = %.3f, want 0.300", got)
	}
	if got := act.intensity(); got < 0.299 || got > 0.301 {
		t.Errorf("the machine was set to %.3f, want 0.300", got)
	}

	if !fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 30.0, 0)) {
		t.Fatal("a second 30%% increase was refused")
	}
	if got := lvl.get(); got < 0.599 || got > 0.601 {
		t.Errorf("after a second +30%%, level = %.3f, want 0.600", got)
	}
}

// Decrease goes back down, and never below zero.
func TestIntensityDecreasesAndFloorsAtZero(t *testing.T) {
	_, g, act, lvl := trackedPair(t)

	fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 50.0, 0))
	if !fireT(g, act, lvl, punish("down"), action(game.TypeIntensityDecrease, 20.0, 0)) {
		t.Fatal("a 20%% decrease was refused")
	}
	if got := lvl.get(); got < 0.299 || got > 0.301 {
		t.Errorf("after +50%% then -20%%, level = %.3f, want 0.300", got)
	}

	// Far more than is set: the machine stops, it does not go negative.
	if !fireT(g, act, lvl, punish("down"), action(game.TypeIntensityDecrease, 90.0, 0)) {
		t.Fatal("a large decrease was refused")
	}
	if got := lvl.get(); got != 0 {
		t.Errorf("after a decrease past zero, level = %.3f, want 0", got)
	}
}

// The guardian's ceiling check adds the delta to the CURRENT level. With
// nothing tracking that level it read a hardcoded zero, so the ceiling never
// bit. Now it does.
func TestTheGuardianCeilingBitesOnAccumulatedIntensity(t *testing.T) {
	_, g, act, lvl := trackedPair(t)

	// Climb to 0.9 in steps the guardian allows.
	for i := 0; i < 3; i++ {
		if !fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 30.0, 0)) {
			t.Fatalf("step %d was refused below the ceiling", i+1)
		}
	}
	if got := lvl.get(); got < 0.899 || got > 0.901 {
		t.Fatalf("level = %.3f, want 0.900 before the ceiling test", got)
	}

	before := lvl.get()
	// 0.9 + 0.3 = 1.2, past MaxIntensity 1.0.
	if fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 30.0, 0)) {
		t.Error("an increase past MaxIntensity was allowed")
	}
	if got := lvl.get(); got != before {
		t.Errorf("a refused increase still moved the level: %.3f -> %.3f", before, got)
	}
}

// Venting drops the level. A stale reading after an emergency stop would tell
// the guardian the machine is still working when it has been shut off.
func TestAnEmergencyStopResetsTheTrackedLevel(t *testing.T) {
	_, g, act, lvl := trackedPair(t)

	fireT(g, act, lvl, punish("up"), action(game.TypeIntensityIncrease, 60.0, 0))
	if lvl.get() == 0 {
		t.Fatal("setup failed: level did not rise")
	}

	if !g.TriggerEmergencyStop(safety.EStopSafetyViolation) {
		t.Fatal("could not latch the emergency stop")
	}
	if got := lvl.get(); got != 0 {
		t.Errorf("after venting, the tracked level is still %.3f, want 0", got)
	}
	_ = act
}
