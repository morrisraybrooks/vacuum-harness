package main

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/fluid"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/motion"
)

// THE SERVER REPORTED EIGHT HEALTHY AGENTS WHILE THREE HAD NO INPUT.
//
// The fluid analyst, the arousal analyst and the motion judge are all
// constructed, registered on the bus and started with no sensors wired.
// Each fails silent: no fluid, no edges, no violations, forever. Nothing
// distinguished that from a quiet session.
func TestBlindAgentsAreNamedAtStartup(t *testing.T) {
	report := blindAgents(
		fluid.NewFluidAnalyst(),
		game.NewArousalAnalyst(),
		motion.NewMotionJudgeAgent(),
	)

	if len(report) != 3 {
		t.Fatalf("got %d blind agents, want 3: %v", len(report), report)
	}
	joined := strings.Join(report, " | ")
	for _, want := range []string{"fluid", "arousal", "motion"} {
		if !strings.Contains(strings.ToLower(joined), want) {
			t.Errorf("the report does not name the %s agent: %s", want, joined)
		}
	}
}

// An agent that HAS sensors must not be listed, or the warning becomes noise
// that everyone learns to ignore.
func TestAWiredAgentIsNotCalledBlind(t *testing.T) {
	a := game.NewArousalAnalyst()
	a.SetSensorCallbacks(func() (float64, error) { return 72, nil }, nil, nil, nil, nil, nil)

	if report := blindAgents(a); len(report) != 0 {
		t.Errorf("a wired analyst was reported blind: %v", report)
	}
}

// Agents with no sensors to wire at all are not blind — they are not
// sensor agents. Passing one must not produce a line.
func TestANonSensorAgentIsNotCalledBlind(t *testing.T) {
	if report := blindAgents(game.NewGameDirector()); len(report) != 0 {
		t.Errorf("the game director has no sensors to wire and was reported blind: %v", report)
	}
}
