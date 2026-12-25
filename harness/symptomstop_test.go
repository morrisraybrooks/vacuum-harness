package harness

import "testing"

// THE SESSION ACTUALLY ENDS ON A SYMPTOM, and is filed as its own reason.
//
// A symptom is not a safeword — the person did not choose to stop, the
// machine stopped because it was hurting them — and the history has to be
// able to tell those apart. Filing it as a safeword would hide how often
// the machine is injuring somebody.
func TestASymptomEndsTheSessionAndIsRecorded(t *testing.T) {
	s := NewGameSession("t", "ruin me", Game{}, nil, NewLogExecutor(40), "")
	turn, err := s.Send(nil, "it's gone numb and something is pinching")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !s.Done() {
		t.Error("the session did not end on a distress report")
	}
	if got := s.EndReason(); got == "safeword" {
		t.Error("a symptom was filed as a safeword; the person did not choose to stop")
	}
	if got := s.EndDetail(); got == "" {
		t.Error("no detail recorded for a distress stop")
	}
	if turn.Text == "" {
		t.Error("the user was told nothing when the machine stopped on them")
	}
}
