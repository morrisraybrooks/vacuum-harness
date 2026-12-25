package harness

import "testing"

// A GAME THAT RESOLVED IS NOT A FAULT.
//
// Found by adversarial play: an Orgasm Control run ended with the Monitor
// reporting outcome "won", and the history showed
//
//	fault — because game won, win condition met
//
// which is a sentence that cannot be true. The local counter had one finish
// against a target of two, so goalMetLocked was false and the reason fell
// through to fault, carrying the Monitor's "won" along as the detail.
//
// EndFault means something stopped the run that was not a person. A game
// reaching its own win condition is the opposite of that. The Monitor owns
// the subtler judgements — whether a finish counted, whether the game is
// over — and when it says the game resolved, that is a resolution.
func TestAWonGameIsNotFiledAsAFault(t *testing.T) {
	s := &Session{orgasms: 1, Goal: "two finishes", goalFromUser: true, outcome: "won"}
	if got := s.monitorEndReasonLocked(); got != EndFinished {
		t.Errorf("a won game filed as %q, want %q", got, EndFinished)
	}
}

// A LOST GAME IS NOT A FAULT, AND NOT A FINISH EITHER.
//
// Losing Edge Training by finishing is the game working, not the machine
// failing, so it is not amber beside real faults. But this test originally
// asserted EndFinished, and that was wrong: adversarial play then showed a
// deliberately lost denial run rendering in green as "session finished",
// indistinguishable from a perfect night. A loss gets its own reason.
func TestALostGameIsNotFiledAsAFault(t *testing.T) {
	s := &Session{orgasms: 1, outcome: "lost"}
	got := s.monitorEndReasonLocked()
	if got == EndFault {
		t.Errorf("a lost game filed as %q", EndFault)
	}
	if got != EndLost {
		t.Errorf("a lost game filed as %q, want %q — a loss must not read as a win", got, EndLost)
	}
}

// AND A REAL FAULT IS STILL A FAULT. This narrows what counts as a fault, so
// the case the label exists for must survive: the Monitor cut the run short,
// no game resolved, the goal was not met.
func TestAMonitorStopWithNoResolutionIsStillAFault(t *testing.T) {
	s := &Session{orgasms: 0, Goal: "two finishes", goalFromUser: true}
	if got := s.monitorEndReasonLocked(); got != EndFault {
		t.Errorf("an unresolved short stop filed as %q, want %q", got, EndFault)
	}
}

// A met goal with no game outcome is still finished, as before.
func TestAMetGoalIsStillFinished(t *testing.T) {
	s := &Session{orgasms: 2, Goal: "two finishes", goalFromUser: true}
	if got := s.monitorEndReasonLocked(); got != EndFinished {
		t.Errorf("a met goal filed as %q, want %q", got, EndFinished)
	}
}
