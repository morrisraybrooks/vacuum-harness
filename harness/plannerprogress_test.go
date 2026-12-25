package harness

import (
	"strings"
	"testing"
)

// THE PLANNER COULD NOT SEE THE SCOREBOARD.
//
// Plan(ctx, goal, history, prev) got the goal, the recent talk and the
// previous plan — never the counts. So with a goal of "two orgasms" and one
// already delivered, the refreshed plan had no way to aim at the second:
// it could only re-read "two orgasms tonight" and start again from the top.
// Refreshing the arc is worth little if the arc cannot see where it is.
func TestThePlannerIsToldWhatHasAlreadyHappened(t *testing.T) {
	prompt := plannerSystemPrompt(
		"two orgasms tonight",
		Plan{Phase: "tease", TargetIntensity: 0.3},
		Progress{Orgasms: 1, Edges: 4},
	)

	if !strings.Contains(prompt, "1 orgasm") {
		t.Errorf("the planner is not told the orgasm count:\n%s", prompt)
	}
	if !strings.Contains(prompt, "4 edge") {
		t.Errorf("the planner is not told the edge count:\n%s", prompt)
	}
}

// At the start there is nothing to report, and the prompt must not claim
// progress that has not happened.
func TestAFreshSessionReportsNoProgress(t *testing.T) {
	prompt := plannerSystemPrompt("two orgasms tonight", Plan{}, Progress{})

	if strings.Contains(prompt, "1 orgasm") || strings.Contains(prompt, "4 edge") {
		t.Errorf("a fresh session's prompt claims progress:\n%s", prompt)
	}
	if !strings.Contains(prompt, "two orgasms tonight") {
		t.Error("the goal is missing from the prompt")
	}
}

// And the counted state has to be stated as fact, not buried, so a goal of
// "twice" can be told apart from "twice more".
func TestTheProgressLineNamesBothCounts(t *testing.T) {
	prompt := plannerSystemPrompt("make me come twice", Plan{Phase: "build"}, Progress{Orgasms: 2, Edges: 9})

	if !strings.Contains(prompt, "2 orgasm") {
		t.Errorf("two orgasms delivered is not in the prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "9 edge") {
		t.Errorf("nine edges is not in the prompt:\n%s", prompt)
	}
}

// A COUNT THAT HAS MET THE GOAL MUST STOP THE CLIMB.
//
// The first run with a refreshing planner overshot a goal of two orgasms to
// EIGHT, and at the last turn the plan still read "drive the second orgasm
// home ... no chance to deny the count" with eight already recorded. The
// planner was being told the number and told not to stop early, and nothing
// told it when to stop at all.
func TestThePlannerIsToldToStopOnceTheGoalIsMet(t *testing.T) {
	prompt := plannerSystemPrompt("two orgasms tonight", Plan{Phase: "climax"}, Progress{Orgasms: 2, Edges: 9})

	low := strings.ToLower(prompt)
	if !strings.Contains(low, "cooldown") {
		t.Errorf("the planner is never told where to go once the goal is met:\n%s", prompt)
	}
	// It must say this in both directions: do not stop early, and do not
	// keep going past the number.
	if !strings.Contains(low, "met") && !strings.Contains(low, "reached") {
		t.Errorf("the prompt does not address the goal being met:\n%s", prompt)
	}
}
