package harness

import "testing"

// THE PLANNING STAGE HAD NO END OF ITS OWN.
//
// It lasts until the model sets ready:true, and nothing made that happen.
// The planner prompt says "do not interrogate", but only once the user
// states NUMBERS outright — so a user who answers in words gets asked
// again, and again. From a real Edge Training session: five exchanges, the
// user giving duration, feel and a safeword, the machine asking about
// intensity TWICE (0.5 or 0.7, then 0.6 or 0.4) and never starting. No
// hardware acts during planning, so the whole session was questions.
//
// Asking the model to stop asking is the same mistake as every other
// instruction this week. After maxPlanningTurns exchanges the session
// leaves the planning stage whether the model is finished or not: it has
// been told enough to begin, and the arc can be revised by replanning once
// something is actually happening.
func TestPlanningEndsOnItsOwnAfterEnoughExchanges(t *testing.T) {
	s := planSession(t)

	for i := 0; i < maxPlanningTurns; i++ {
		s.mu.Lock()
		if !s.planning {
			s.mu.Unlock()
			t.Fatalf("left the planning stage after %d exchanges, before the cap", i)
		}
		s.notePlanningTurnLocked()
		s.mu.Unlock()
	}

	s.mu.Lock()
	still := s.planning
	s.mu.Unlock()
	if still {
		t.Errorf("still planning after %d exchanges — the stage has no end of its own", maxPlanningTurns)
	}
}

// A SHORT SETUP IS LEFT ALONE. Someone who wants to talk the arc through
// for a turn or two must still be able to.
func TestAShortSetupIsNotCutOff(t *testing.T) {
	s := planSession(t)

	s.mu.Lock()
	s.notePlanningTurnLocked()
	still := s.planning
	s.mu.Unlock()

	if !still {
		t.Error("the planning stage ended after a single exchange")
	}
}

// SAYING GO STILL WINS, and immediately — the cap is a backstop, never a
// minimum number of questions to sit through.
func TestSayingGoStillEndsPlanningAtOnce(t *testing.T) {
	s := planSession(t)

	s.mu.Lock()
	s.leaveplanningIfToldLocked("go")
	still := s.planning
	s.mu.Unlock()

	if still {
		t.Error("saying go did not end the planning stage")
	}
}

// AND THE CAP DOES NOT RE-ARM A FINISHED SESSION.
func TestTheCapDoesNotRestartADoneSession(t *testing.T) {
	s := planSession(t)
	s.mu.Lock()
	s.done = true
	for i := 0; i < maxPlanningTurns+2; i++ {
		s.notePlanningTurnLocked()
	}
	done := s.done
	s.mu.Unlock()

	if !done {
		t.Error("the planning cap revived a finished session")
	}
}

func planSession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	return NewGameSession("p", "edge me", free, nil, NewLogExecutor(20), "")
}
