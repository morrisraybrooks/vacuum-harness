package harness

import "testing"

func TestAShellTripEndsTheSession(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	if !s.Done() {
		t.Error("session still running after a grip failure")
	}
	if got := s.EndReason(); got != EndGripFailure {
		t.Errorf("endReason = %q, want %q", got, EndGripFailure)
	}
}

func TestAShellTripReadsAsAFaultNotAFinish(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	if got := s.EndReason(); got == EndFinished {
		t.Error("a grip failure was filed as a clean finish")
	}
}

// REVIEW FOCUS 5. A safeword already running must not be overwritten.
func TestASafewordAlreadyRunningOutranksATrip(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.stopNow("user said stop", true)
	before := s.EndReason()
	s.ShellTripped()
	if got := s.EndReason(); got != before {
		t.Errorf("endReason changed from %q to %q; the user's stop is the record", before, got)
	}
}

func TestATripOnAnAlreadyEndedSessionIsSafe(t *testing.T) {
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, NewLogExecutor(40), "")
	s.ShellTripped()
	s.ShellTripped() // must not panic or double-vent
	if got := s.EndReason(); got != EndGripFailure {
		t.Errorf("endReason = %q after a second trip, want %q", got, EndGripFailure)
	}
}

// A SECOND TRIP MUST NOT RE-RUN THE STOP'S ACTIONS.
//
// Probe note: deleting ShellTripped's `if s.Done()` guard broke none of the
// tests above, because noteEndLocked already refuses to overwrite an ending.
// That protects the RECORD, not the HARDWARE — without the guard, stopNow
// runs again and re-issues its vent actions on a session whose lines may be
// gone. This is the test the guard actually needs.
func TestASecondTripIssuesNoFurtherActions(t *testing.T) {
	exec := NewLogExecutor(40)
	s := NewGameSession("t", "play", Game{Objective: "edge"}, nil, exec, "")

	s.ShellTripped()
	after := len(exec.Log())

	s.ShellTripped()
	if got := len(exec.Log()); got != after {
		t.Errorf("a second trip issued %d more actions; the stop must not re-run", got-after)
	}
}
