package harness

import "testing"

// THE OPERATOR ENDING A SESSION MUST RECORD HOW IT ENDED.
//
// This is the root cause behind the green "session finished" row for a
// denial run that was lost. The chain was:
//
//	Operator emits end_session -> ended = true -> s.done = true
//	    ...and nothing else. No reason recorded.
//	s.EndReason() returns ""
//	outcomeOf(s, "session finished") substitutes its fallback
//	the history paints it green
//
// Every other way a session can end records a reason. This one — the
// ordinary way most sessions end — recorded none, so the fallback decided,
// and the fallback says every unlabelled ending was a success.
func TestAnOperatorEndRecordsItsReason(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.noteOperatorEndLocked()
	if got := s.EndReason(); got == "" {
		t.Error("an Operator end recorded no reason; the history fallback decides instead")
	}
}

// AND A LOST GAME ENDED BY THE OPERATOR IS RECORDED AS LOST, which is the
// case that was rendering as a clean win.
func TestAnOperatorEndOnALostGameIsRecordedAsLost(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.outcome = "lost"
	s.mu.Unlock()
	s.noteOperatorEndLocked()
	if got := s.EndReason(); got != EndLost {
		t.Errorf("a lost game ended by the Operator recorded %q, want %q", got, EndLost)
	}
}

// A WON GAME IS STILL FINISHED.
func TestAnOperatorEndOnAWonGameIsFinished(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.outcome = "won"
	s.mu.Unlock()
	s.noteOperatorEndLocked()
	if got := s.EndReason(); got != EndFinished {
		t.Errorf("a won game recorded %q, want %q", got, EndFinished)
	}
}

// AN ALREADY-RECORDED REASON IS NOT OVERWRITTEN. A safeword that also
// produced an end_session must stay a safeword.
func TestAnOperatorEndDoesNotOverwriteARecordedReason(t *testing.T) {
	s := NewGameSession("t", "", Game{}, nil, NewLogExecutor(40), "")
	s.mu.Lock()
	s.noteEndLocked(EndSafeword, "red")
	s.mu.Unlock()
	s.noteOperatorEndLocked()
	if got := s.EndReason(); got != EndSafeword {
		t.Errorf("reason became %q, overwriting the safeword", got)
	}
}
