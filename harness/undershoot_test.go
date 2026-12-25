package harness

import (
	"strings"
	"testing"
)

func climaxPromptSession(t *testing.T, goal string, orgasms int, phase string, target float64) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", goal, free, nil, NewLogExecutor(10), "")
	s.mu.Lock()
	s.planning = false
	s.orgasms = orgasms
	s.plan = Plan{Phase: phase, TargetIntensity: target, ApproxSeconds: 120,
		Mood: "relentless", Note: "finish it"}
	s.mu.Unlock()
	return s
}

// THE FLOOR RAISED A NUMBER THE OPERATOR READ AS A MAXIMUM.
//
// The plan reached the Operator as:
//
//	Phase "climax", mood "...", keep intensity at or below 0.70
//
// target_intensity was presented purely as a ceiling, so forcing the phase
// to climax and the number to 0.70 obliged the Operator to do nothing at
// all: sitting at 0.05 complies with "at or below 0.70". It edged ten times
// in one run and never finished, which is exactly what it was told it could
// do. Raising a ceiling cannot make anything happen.
func TestAtClimaxTheIntensityIsATargetNotACeiling(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 0, "climax", 0.70)
	prompt := s.systemPrompt()

	low := strings.ToLower(prompt)
	if strings.Contains(low, "at or below 0.70") && !strings.Contains(low, "bring the intensity up to") {
		t.Errorf("at climax the intensity is still framed only as a ceiling:\n%s", planLineOf(prompt))
	}
	if !strings.Contains(low, "do not back off") && !strings.Contains(low, "not back off") {
		t.Errorf("the Operator is not told to stop backing off at climax:\n%s", planLineOf(prompt))
	}
}

// AND IT IS TOLD THAT EDGING IS NOT THE JOB HERE. "edge" means approach and
// back off; reporting edges during a climax the user asked for is the
// undershoot, stated in the Operator's own vocabulary.
func TestAtClimaxTheOperatorIsToldNotToEdge(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 0, "climax", 0.70)
	low := strings.ToLower(s.systemPrompt())

	if !strings.Contains(low, "edge") {
		t.Fatal("the prompt does not mention edging at all")
	}
	if !strings.Contains(low, "do not edge") && !strings.Contains(low, "stop edging") {
		t.Errorf("the Operator is not told to stop edging at climax:\n%s", planLineOf(s.systemPrompt()))
	}
}

// OUTSIDE CLIMAX NOTHING CHANGES. A tease phase must still read as a
// ceiling, or the floor has leaked into every phase of every session.
func TestOutsideClimaxTheIntensityStaysACeiling(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 0, "tease", 0.30)
	low := strings.ToLower(s.systemPrompt())

	if !strings.Contains(low, "at or below 0.30") {
		t.Errorf("a tease phase no longer reads as a ceiling:\n%s", planLineOf(s.systemPrompt()))
	}
	if strings.Contains(low, "do not back off") {
		t.Errorf("the climax wording leaked into a tease phase:\n%s", planLineOf(s.systemPrompt()))
	}
}

// AND ONCE THE GOAL IS MET IT GOES BACK TO BEING A CEILING. The drive-to
// wording must not survive the number being reached, or the machine is told
// to push after the user has had what they asked for.
func TestOnceTheGoalIsMetTheDriveWordingIsGone(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 2, "climax", 0.70)
	low := strings.ToLower(s.systemPrompt())

	if strings.Contains(low, "do not back off") {
		t.Errorf("the goal is met and the Operator is still told not to back off:\n%s", planLineOf(s.systemPrompt()))
	}
}

// A goal that asked for no orgasm must never see the drive-to wording.
func TestADenialGoalNeverSeesTheDriveWording(t *testing.T) {
	s := climaxPromptSession(t, "edge me all night, no orgasm", 0, "climax", 0.70)
	low := strings.ToLower(s.systemPrompt())

	if strings.Contains(low, "do not back off") {
		t.Errorf("a denial goal was told to drive to a finish:\n%s", planLineOf(s.systemPrompt()))
	}
}

// planLineOf pulls the plan sentence out for readable failures.
func planLineOf(prompt string) string {
	for _, line := range strings.Split(prompt, "\n") {
		if strings.Contains(line, "Phase ") {
			return strings.TrimSpace(line)
		}
	}
	return "(no plan line found)"
}

// THE OPERATOR WAS NEVER TOLD THE GOAL WAS MET.
//
// Only the planner's prompt mentioned it. So once the count reached the
// number the Operator carried on exactly as before, and over eight turns a
// goal of two reached six — held at two for two turns, then +2, then +2.
// The wind-down brings the level down at the END of a turn; it cannot stop
// the turn that is already driving.
func TestTheOperatorIsToldWhenTheGoalIsMet(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 2, "climax", 0.70)
	low := strings.ToLower(s.systemPrompt())

	if !strings.Contains(low, "already had") && !strings.Contains(low, "goal is met") {
		t.Errorf("the Operator is not told the count has reached the number:\n%s", planLineOf(s.systemPrompt()))
	}
	if !strings.Contains(low, "do not drive for another") {
		t.Errorf("the Operator is not told to stop driving for another finish:\n%s", planLineOf(s.systemPrompt()))
	}
}

// While the goal is still short, that wording must be absent.
func TestAShortfallIsNotToldTheGoalIsMet(t *testing.T) {
	s := climaxPromptSession(t, "two orgasms", 1, "climax", 0.70)
	low := strings.ToLower(s.systemPrompt())

	if strings.Contains(low, "do not drive for another") {
		t.Errorf("one of two orgasms was reported to the Operator as meeting the goal:\n%s", planLineOf(s.systemPrompt()))
	}
}

// A goal with no number never sees it either: there is nothing to have met.
func TestAGoalWithNoNumberIsNeverReportedMet(t *testing.T) {
	s := climaxPromptSession(t, "edge me all night, no orgasm", 3, "tease", 0.30)
	low := strings.ToLower(s.systemPrompt())

	if strings.Contains(low, "do not drive for another") {
		t.Errorf("a goal naming no number was reported as met:\n%s", planLineOf(s.systemPrompt()))
	}
}
