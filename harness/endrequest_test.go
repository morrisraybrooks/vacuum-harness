package harness

import "testing"

// THE MACHINE PROMISED A SECOND FINISH AND ENDED THE SESSION IN THE SAME
// BREATH.
//
// Live run, goal "two finishes, both on your command". After granting the
// first it said: "We're not stopping. Second one's coming right behind — on
// my next word." The action list for that same turn ended:
//
//	pulse 0.80 for 10000ms
//	end session
//
// One finish delivered, one promised, the machine vented. The prose is the
// Operator talking and end_session is the Operator acting, and nothing made
// the two agree.
//
// An Operator asking to end while the user's own stated count is unmet is
// asking to abandon the session, so the ask is not honoured.
func TestAnOperatorCannotEndASessionShortOfTheGoal(t *testing.T) {
	s := &Session{Goal: "two finishes, both on your command", goalFromUser: true}

	s.orgasms = 0
	if s.honorEndRequestLocked() {
		t.Error("ended with 0 of 2 finishes delivered")
	}
	s.orgasms = 1
	if s.honorEndRequestLocked() {
		t.Error("ended with 1 of 2 finishes delivered — the live bug")
	}
}

// ONCE THE GOAL IS MET, ENDING IS THE OPERATOR'S CALL. The arc is finished;
// it knows better than this rule when the session is over.
func TestAnOperatorEndsFreelyOnceTheGoalIsMet(t *testing.T) {
	s := &Session{Goal: "two finishes, both on your command", goalFromUser: true}
	s.orgasms = 2
	if !s.honorEndRequestLocked() {
		t.Error("refused to end after the goal was met")
	}
	s.orgasms = 3
	if !s.honorEndRequestLocked() {
		t.Error("refused to end past the goal")
	}
}

// WITH NO COUNT OF THE USER'S OWN, THE OPERATOR IS NOT SECOND-GUESSED.
// Only the user's words carry a number (see effectiveTargetLocked). A free
// play session, or a goal with no count in it, ends when the Operator says
// so — there is nothing to measure "short" against, and inventing one would
// hold a session open that everybody is finished with.
func TestWithNoStatedCountTheOperatorDecides(t *testing.T) {
	for _, s := range []*Session{
		{Goal: "take me apart", goalFromUser: true},
		{Goal: "two finishes", goalFromUser: false}, // count, but not from the user
		{Goal: ""},
	} {
		if !s.honorEndRequestLocked() {
			t.Errorf("refused to end a session with no stated count: %q", s.Goal)
		}
	}
}

// A SESSION THAT REACHED ITS GOAL DID NOT END IN A FAULT.
//
// Every Monitor stop was filed as "fault", including one that stopped a
// session whose goal was complete. The history page paints a fault amber,
// next to the red of a safeword — so a run that did exactly what was asked
// shows up looking like something went wrong.
//
// That matters more than a cosmetic label: the history is the only place
// drift like this gets caught, and a record that cries fault on good runs
// is a record nobody can read.
func TestAMonitorStopOnAMetGoalIsNotAFault(t *testing.T) {
	s := &Session{Goal: "two finishes", goalFromUser: true}
	s.orgasms = 2
	if got := s.monitorEndReasonLocked(); got != EndFinished {
		t.Errorf("goal met, Monitor stopped: filed as %q, want %q", got, EndFinished)
	}
}

// AND A STOP SHORT OF THE GOAL IS STILL A FAULT. Something cut this run
// off, and the record has to say so.
func TestAMonitorStopShortOfTheGoalIsStillAFault(t *testing.T) {
	s := &Session{Goal: "two finishes", goalFromUser: true}
	s.orgasms = 1
	if got := s.monitorEndReasonLocked(); got != EndFault {
		t.Errorf("goal unmet, Monitor stopped: filed as %q, want %q", got, EndFault)
	}
	free := &Session{Goal: "take me apart", goalFromUser: true}
	if got := free.monitorEndReasonLocked(); got != EndFault {
		t.Errorf("no stated count, Monitor stopped: filed as %q, want %q", got, EndFault)
	}
}
