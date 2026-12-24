package arousal

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
)

// This package is a thin alias over game.ArousalAnalyst. The thing worth
// pinning is that it stays an alias: if it ever became a distinct type, code
// written against either name would stop interoperating, and nothing in the
// build would say so.
func TestArousalAnalystIsTheGameAnalyst(t *testing.T) {
	a := NewArousalAnalyst()
	if a == nil {
		t.Fatal("NewArousalAnalyst returned nil")
	}

	// Assignable in both directions: that is what "type alias" has to mean.
	var asGame *game.ArousalAnalyst = a
	var asLocal *ArousalAnalyst = asGame
	if asLocal != a {
		t.Error("the alias does not round-trip to the same value")
	}

	// And it is a real agent, not a shell.
	var _ core.Agent = a
	if a.GetID() == "" {
		t.Error("the analyst has no agent id")
	}
}

func TestTheAliasedAnalystInitializesAndStarts(t *testing.T) {
	a := NewArousalAnalyst()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.Stop(); err != nil {
		t.Errorf("Stop: %v", err)
	}
}
