package consequence

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
)

// This package is now a thin alias over game.ConsequenceDirector. What is
// worth pinning is that it stays an alias: if it became a distinct type,
// code written against either name would stop interoperating and nothing in
// the build would say so.
//
// It previously declared its own Consequence{ID, Name} with no connection to
// the real consequence system, so these tests also stand as the record that
// the two names now mean one thing.
func TestConsequenceDirectorIsTheGameDirector(t *testing.T) {
	d := NewConsequenceDirector()
	if d == nil {
		t.Fatal("NewConsequenceDirector returned nil")
	}

	// Assignable in both directions: that is what a type alias has to mean.
	var asGame *game.ConsequenceDirector = d
	var asLocal *ConsequenceDirector = asGame
	if asLocal != d {
		t.Error("the alias does not round-trip to the same value")
	}

	var _ core.Agent = d
	if d.GetID() == "" {
		t.Error("the director has no agent id")
	}
}

// The Consequence type must be the real one, with the fields the consequence
// system actually uses, not a two-field stand-in.
func TestConsequenceIsTheRealType(t *testing.T) {
	var c Consequence
	var asGame game.Consequence = c
	_ = asGame

	c.ID = "punishment_tens_mild"
	c.Name = "A mild shock"
	c.Intensity = 0.3
	c.DurationMs = 500

	if c.ID != "punishment_tens_mild" || c.Name != "A mild shock" {
		t.Errorf("identity fields did not hold: %+v", c)
	}
	if c.Intensity != 0.3 || c.DurationMs != 500 {
		t.Error("the configuration fields are missing: this is not the real Consequence type")
	}
}

func TestTheAliasedDirectorInitializesAndStarts(t *testing.T) {
	d := NewConsequenceDirector()
	if err := d.Initialize(core.DefaultAgentConfig(d.GetID(), d.GetName(), d.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// A real director ships with its catalog of consequences. The stub this
	// package used to be had none.
	if _, ok := d.GetConsequence("reward_audio_praise"); !ok {
		t.Error("the director has no consequences configured")
	}

	if err := d.Stop(); err != nil {
		t.Errorf("Stop: %v", err)
	}
}
