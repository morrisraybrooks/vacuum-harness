package harness

import "testing"

// SPENDING A CONSEQUENCE ENDS THE SESSION, AND THAT ENDING HAS A REASON.
//
// This is the THIRD place tonight that set done = true and recorded
// nothing, and it is the one a lost game actually travels through: a loss
// arms a penalty, the penalty is served on the next turn, and spendPenalty
// closes the session. EndReason stayed empty, outcomeOf substituted
// "session finished", and the history painted a lost denial run green.
//
// I fixed the Operator path first and re-ran the game, and it was STILL
// green — which is how this one surfaced. Two fixes for one row.
func TestSpendingAPenaltyRecordsTheLoss(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.penalizing = true
	s.outcome = "lost"
	s.mu.Unlock()

	s.spendPenalty()

	if !s.Done() {
		t.Fatal("spendPenalty did not end the session")
	}
	if got := s.EndReason(); got != EndLost {
		t.Errorf("spent penalty recorded %q, want %q", got, EndLost)
	}
}

// SPENDING A REWARD RECORDS THE WIN, same gap, same place.
func TestSpendingARewardRecordsTheWin(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.rewarding = true
	s.outcome = "won"
	s.mu.Unlock()

	s.spendReward()

	if !s.Done() {
		t.Fatal("spendReward did not end the session")
	}
	if got := s.EndReason(); got == "" {
		t.Error("spent reward recorded no reason")
	}
	if got := s.EndReason(); got == EndLost {
		t.Errorf("a won game recorded %q", got)
	}
}

// NEITHER OVERWRITES A REASON ALREADY ON THE RECORD.
func TestSpendingDoesNotOverwriteASafeword(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.penalizing = true
	s.outcome = "lost"
	s.noteEndLocked(EndSafeword, "red")
	s.mu.Unlock()

	s.spendPenalty()

	if got := s.EndReason(); got != EndSafeword {
		t.Errorf("reason became %q, overwriting the safeword", got)
	}
}
