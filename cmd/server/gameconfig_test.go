package main

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
)

// cfgGuardian is a started guardian with sane readings, so a consequence is
// vetted on its merits and not refused for want of a sensor.
func cfgGuardian(t *testing.T) *safety.SafetyGuardianAgent {
	t.Helper()
	g := safety.NewSafetyGuardianAgent()
	if err := g.Initialize(core.DefaultAgentConfig(g.GetID(), g.GetName(), g.GetDescription())); err != nil {
		t.Fatalf("Initialize guardian: %v", err)
	}
	g.SetHardwareCallbacks(
		func() float64 { return 5.0 },
		func() float64 { return 5.0 },
		func() float64 { return 25.0 },
		func() float64 { return 0.2 },
		func() int { return 0 },
		func(r safety.EmergencyStopReason) bool { return true },
	)
	return g
}

// cfgRun drives one consequence with a given game config in force.
func cfgRun(t *testing.T, cfg game.GameConfig, present bool, a game.ConsequenceAction) *fakeActuator {
	t.Helper()
	m := &fakeActuator{}
	g := cfgGuardian(t)
	src := func() (game.GameConfig, bool) { return cfg, present }
	hardwareActionWithConfig(g, m, newIntensityLevel(), src)(
		game.Consequence{ID: "c1", Name: "t", Category: game.CategoryPunishment}, a)
	return m
}

// THE GAME'S INTENSITY MULTIPLIER REACHED NOTHING.
//
// Presets set it from 0.5 to 1.8 — a 3.6x spread — and the only other code
// touching it multiplied it by 1.1. Nothing read the product. The beginner
// preset asks for 0.5 and the machine delivered full scale.
//
// GameConfig.TargetIntensity, the field it looks like it should scale, is
// not read anywhere either: every TargetIntensity read in the repo is on
// harness.Plan, a different type in a different system. The consequence
// path is the one place a game's config can reach the pump, so that is
// where the multiplier is applied.
func TestTheGameIntensityMultiplierSoftensAConsequence(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.IntensityMultiplier = 0.5

	m := cfgRun(t, cfg, true, action(game.TypeTensShock, 60.0, 1000))

	// 60% of full scale, halved by the multiplier.
	if got := m.lastIntensity; got < 0.29 || got > 0.31 {
		t.Errorf("tens ran at %.3f, want about 0.30 (60%% halved)", got)
	}
}

func TestAMultiplierOfOneChangesNothing(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.IntensityMultiplier = 1.0

	m := cfgRun(t, cfg, true, action(game.TypeTensShock, 60.0, 1000))

	if got := m.lastIntensity; got < 0.59 || got > 0.61 {
		t.Errorf("tens ran at %.3f, want about 0.60", got)
	}
}

// IT MAY ONLY SOFTEN. The hard presets ask for 1.5 and 1.8, and applying
// those in full would make every punishment on this machine up to 80%
// harder than it is today — a change to what the hardware does to a body,
// made by wiring up a field nobody has been able to feel yet. A multiplier
// that only reduces fixes the dangerous direction (beginner at 0.5
// delivering full scale) and cannot introduce a new one.
func TestAMultiplierAboveOneDoesNotRaiseIntensity(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.IntensityMultiplier = 1.8

	m := cfgRun(t, cfg, true, action(game.TypeTensShock, 60.0, 1000))

	// IT MUST STILL HAVE RUN. Asserting only "not above 0.60" passes just as
	// well when the action was vetoed outright and the fake never recorded
	// anything — which is what probing this guard revealed. The claim is
	// that 1.8 is ignored, not that something somewhere stopped it.
	if len(m.calls) == 0 {
		t.Fatal("the consequence never reached the machine at all")
	}
	if got := m.lastIntensity; got < 0.59 || got > 0.61 {
		t.Errorf("tens ran at %.3f, want the unraised 0.60", got)
	}
}

// A NONSENSE MULTIPLIER IS NOT A LICENCE. Zero or negative must not invert
// or silently zero the safety arithmetic further down.
func TestANonsenseMultiplierIsIgnored(t *testing.T) {
	for _, mult := range []float64{0, -1, -0.5} {
		cfg := game.DefaultGameConfig()
		cfg.IntensityMultiplier = mult

		m := cfgRun(t, cfg, true, action(game.TypeTensShock, 60.0, 1000))
		if got := m.lastIntensity; got < 0.59 || got > 0.61 {
			t.Errorf("multiplier %.1f gave %.3f, want the unscaled 0.60", mult, got)
		}
	}
}

// WITH NO GAME RUNNING, NOTHING IS SCALED. A consequence can fire outside a
// game session, and it must behave exactly as it did before.
func TestWithNoGameRunningNothingIsScaled(t *testing.T) {
	m := cfgRun(t, game.GameConfig{}, false, action(game.TypeTensShock, 60.0, 1000))

	if got := m.lastIntensity; got < 0.59 || got > 0.61 {
		t.Errorf("tens ran at %.3f with no game in force, want 0.60", got)
	}
}

// ENABLECONSEQUENCES: FALSE STILL DROVE THE PUMP. The ConsequenceDirector
// never consulted game config, so a game that switched consequences off got
// them anyway — punishment on the hardware, from a setting that read as
// off.
func TestConsequencesOffStopsTheHardware(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.EnableConsequences = false

	m := cfgRun(t, cfg, true, action(game.TypeTensShock, 60.0, 1000))

	if len(m.calls) != 0 {
		t.Errorf("consequences are off and the machine was still driven: %v", m.calls)
	}
}

// A REWARD IS A CONSEQUENCE TOO, and off means off.
func TestConsequencesOffStopsRewardsAsWell(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.EnableConsequences = false
	m := &fakeActuator{}
	g := cfgGuardian(t)
	src := func() (game.GameConfig, bool) { return cfg, true }

	hardwareActionWithConfig(g, m, newIntensityLevel(), src)(
		game.Consequence{ID: "c1", Name: "r", Category: game.CategoryReward},
		action(game.TypePleasureBurst, 20.0, 500))

	if len(m.calls) != 0 {
		t.Errorf("consequences are off and a reward still drove the machine: %v", m.calls)
	}
}

// The default config leaves consequences on, so nothing shipped changes.
func TestTheDefaultConfigLeavesConsequencesOn(t *testing.T) {
	m := cfgRun(t, game.DefaultGameConfig(), true, action(game.TypeTensShock, 60.0, 1000))

	if len(m.calls) == 0 {
		t.Error("the default config suppressed a consequence")
	}
}

// THE SERVER MUST ACTUALLY ASK. A field wired only in a test is the bug
// being fixed, wearing a passing suite. This pins the director's snapshot
// to the source type the consequence path consumes, so the two cannot drift
// apart without the build breaking.
func TestTheGameDirectorSatisfiesTheConfigSource(t *testing.T) {
	d := game.NewGameDirector()
	var src gameConfigSource = gameConfigFrom(d.GetCurrentGameSnapshot)

	cfg, running := src()
	if running {
		t.Errorf("a fresh director reports a game in force: %+v", cfg)
	}
}

// A PAUSED GAME'S SETTINGS DO NOT APPLY. A session nobody is in must not go
// on softening or suppressing what happens next.
func TestOnlyARunningGameSoftensAnything(t *testing.T) {
	cfg := game.DefaultGameConfig()
	cfg.EnableConsequences = false

	for _, st := range []game.GameState{
		game.GameStateIdle, game.GameStatePaused, game.GameStateStarting,
	} {
		src := gameConfigFrom(func() (game.GameSession, bool) {
			return game.GameSession{State: st, Config: cfg}, true
		})
		if _, ok := src(); ok {
			t.Errorf("a game in state %q was treated as in force", st)
		}
	}

	src := gameConfigFrom(func() (game.GameSession, bool) {
		return game.GameSession{State: game.GameStateRunning, Config: cfg}, true
	})
	if _, ok := src(); !ok {
		t.Error("a running game was not treated as in force")
	}
}
