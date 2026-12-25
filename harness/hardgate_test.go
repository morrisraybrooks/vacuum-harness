package harness

import (
	"strings"
	"testing"
)

func gateSession(t *testing.T, goal string, orgasms int) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", goal, free, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.planning = false
	s.orgasms = orgasms
	s.rampStep = 0 // this file is about the gate, not how fast the level climbs
	s.mu.Unlock()
	return s
}

func stim(level float64) Action {
	return Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": level}}
}

// THE GATE. Instructions reduced the over-delivery three times running and
// never ended it, because the Operator's event reporting is not under code
// control. Once the count reaches the number, stimulation is refused here —
// a gate, not a request.
func TestStimulationIsRefusedOnceTheGoalIsMet(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	for _, a := range []Action{
		stim(0.8),
		{Type: ActionPulse, Params: map[string]interface{}{"intensity": 0.7, "duration_ms": 5000.0}},
		{Type: ActionTens, Params: map[string]interface{}{"intensity": 0.5, "duration_ms": 2000.0}},
	} {
		res := s.execCapped(a)
		if res.OK {
			t.Errorf("%s was executed after the goal was met", a.Type)
		}
		if !strings.Contains(strings.ToLower(res.Detail), "goal") {
			t.Errorf("%s was refused without saying why: %q", a.Type, res.Detail)
		}
	}
}

// AND WHILE THE GOAL IS SHORT, NOTHING IS GATED.
func TestStimulationRunsWhileTheGoalIsShort(t *testing.T) {
	s := gateSession(t, "two orgasms", 1)

	if res := s.execCapped(stim(0.8)); !res.OK {
		t.Errorf("stimulation was refused with the goal still short: %q", res.Detail)
	}
}

// COMING DOWN IS NEVER GATED. windDown sets the level to 0, and a gate that
// blocked it would pin the machine at whatever the last climax step set.
func TestTheGateNeverBlocksComingDown(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	if res := s.execCapped(stim(0)); !res.OK {
		t.Errorf("setting the level to 0 was refused after the goal was met: %q", res.Detail)
	}
}

// NOR ENDING THE SESSION. This is the safety case: end_session is the vent.
func TestTheGateNeverBlocksTheVent(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	if res := s.execCapped(Action{Type: ActionEndSession}); !res.OK {
		t.Errorf("the vent was refused after the goal was met: %q", res.Detail)
	}
}

// Talking and waiting are not stimulation.
func TestTheGateDoesNotSilenceTheMachine(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	for _, a := range []Action{
		{Type: ActionSpeak, Params: map[string]interface{}{"text": "stay with me"}},
		{Type: ActionWait, Params: map[string]interface{}{"seconds": 3.0}},
	} {
		if res := s.execCapped(a); !res.OK {
			t.Errorf("%s was refused after the goal was met: %q", a.Type, res.Detail)
		}
	}
}

// A goal naming no number gates nothing: there is no number to have reached.
func TestAGoalWithNoNumberGatesNothing(t *testing.T) {
	s := gateSession(t, "edge me all night, no orgasm", 5)

	if res := s.execCapped(stim(0.3)); !res.OK {
		t.Errorf("a goal naming no number gated stimulation: %q", res.Detail)
	}
}

// --- asking for another lifts the gate, through the planner ----------------

func TestAskingForAnotherIsRecognised(t *testing.T) {
	for _, s := range []string{
		"again", "Again.", "I want to cum again", "make me come again",
		"another", "another one", "one more", "once more", "give me one more",
		"one more time", "I can go again", "round two",
	} {
		if !isAnotherRequest(s) {
			t.Errorf("isAnotherRequest(%q) = false, want true", s)
		}
	}
}

func TestOrdinaryTalkIsNotAskingForAnother(t *testing.T) {
	for _, s := range []string{
		"that was good", "thank you", "I need a minute",
		"stop", "red", "", "how was that",
		// ENCOURAGEMENT IS NOT A REQUEST FOR ANOTHER ORGASM. These used to
		// count, and because people say them every turn the target rose every
		// turn: the gate never fired once in three live runs.
		"keep going", "don't stop", "dont stop", "carry on", "more",
	} {
		if isAnotherRequest(s) {
			t.Errorf("isAnotherRequest(%q) = true, want false", s)
		}
	}
}

// ASKING FOR ANOTHER RAISES THE NUMBER AND SENDS IT BACK TO THE PLANNER.
//
// The gate is lifted by the user, not by the machine talking itself round:
// the number they named is the number they agreed to, and another one is a
// NEW decision. So it raises the target by one and forces a replan, which
// is how the planner builds the arc for it.
func TestAskingForAnotherRaisesTheTargetAndReplans(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	s.mu.Lock()
	met := s.goalMetLocked()
	s.mu.Unlock()
	if !met {
		t.Fatal("precondition: the goal should be met at two")
	}

	s.mu.Lock()
	s.noteAnotherRequestLocked("I want to cum again")
	target := s.effectiveTargetLocked()
	replan := s.needReplan
	s.mu.Unlock()

	if target != 3 {
		t.Errorf("effective target = %d after asking for another, want 3", target)
	}
	if !replan {
		t.Error("asking for another did not trigger a replan")
	}

	// And the gate is open again.
	if res := s.execCapped(stim(0.8)); !res.OK {
		t.Errorf("stimulation still refused after the user asked for another: %q", res.Detail)
	}
}

// ASKING WHILE STILL SHORT MUST NOT INFLATE THE GOAL. "Don't stop" during
// the first one is encouragement, not a request for a third.
func TestAskingWhileShortDoesNotInflateTheTarget(t *testing.T) {
	s := gateSession(t, "two orgasms", 1)

	s.mu.Lock()
	s.noteAnotherRequestLocked("don't stop")
	target := s.effectiveTargetLocked()
	s.mu.Unlock()

	if target != 2 {
		t.Errorf("effective target = %d, want 2 — asking while short inflated the goal", target)
	}
}

// Each ask is worth exactly one more, not an open licence.
func TestEachAskIsWorthOneMore(t *testing.T) {
	s := gateSession(t, "two orgasms", 2)

	s.mu.Lock()
	s.noteAnotherRequestLocked("again")
	first := s.effectiveTargetLocked()
	// Still short of the new target now, so a second ask changes nothing.
	s.noteAnotherRequestLocked("again")
	second := s.effectiveTargetLocked()
	s.mu.Unlock()

	if first != 3 {
		t.Errorf("after one ask the target is %d, want 3", first)
	}
	if second != 3 {
		t.Errorf("a second ask while short of the new target raised it to %d, want 3", second)
	}
}
