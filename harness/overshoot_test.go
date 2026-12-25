package harness

import "testing"

func goalSession(t *testing.T, goal string, orgasms int) *Session {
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
	s.mu.Unlock()
	return s
}

// THE NUMBER THE USER SAID IS THE NUMBER THEY CONSENTED TO.
//
// A turn is a loop of several model calls, and events used to be collected
// across all of them and scored once at the end. So the count could not
// change mid-turn: the machine kept driving at climax through every
// remaining step before anything noticed the goal was met. A goal of two
// reached three in one run and six in another.
func TestTheGoalIsMetOnceTheCountReachesTheNumber(t *testing.T) {
	cases := []struct {
		goal    string
		orgasms int
		met     bool
	}{
		{"two orgasms", 0, false},
		{"two orgasms", 1, false},
		{"two orgasms", 2, true},
		{"two orgasms", 5, true},
		{"make me come", 0, false},
		{"make me come", 1, true},
		// No number asked for, so there is nothing to have met.
		{"edge me all night, no orgasm", 3, false},
		{"", 3, false},
	}
	for _, c := range cases {
		s := goalSession(t, c.goal, c.orgasms)
		s.mu.Lock()
		got := s.goalMetLocked()
		s.mu.Unlock()
		if got != c.met {
			t.Errorf("goal %q with %d orgasms: goalMetLocked = %v, want %v",
				c.goal, c.orgasms, got, c.met)
		}
	}
}

// Met and due are opposites for a goal that names a number: the machine is
// either still working or finished, never both.
func TestMetAndDueAreNeverBothTrue(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 9} {
		s := goalSession(t, "two orgasms", n)
		s.mu.Lock()
		met, due := s.goalMetLocked(), s.climaxDueLocked()
		s.mu.Unlock()
		if met && due {
			t.Errorf("%d orgasms against a goal of two: met and due both true", n)
		}
		if !met && !due {
			t.Errorf("%d orgasms against a goal of two: neither met nor due", n)
		}
	}
}

// WHEN THE GOAL IS MET THE MACHINE COMES DOWN. Breaking out of the loop is
// not enough on its own: set_intensity persists, so stopping mid-turn would
// otherwise leave the pump wherever the last climax action put it until the
// user happens to say something.
func TestMeetingTheGoalBringsTheIntensityDown(t *testing.T) {
	// Start one SHORT of the goal: the hard gate refuses stimulation once the
	// goal is met, so driving the level up has to happen while there is
	// still one to go — which is also the only order a real session can run
	// in. Reaching the number is what the wind-down then responds to.
	s := goalSession(t, "two orgasms", 1)

	// Drive it up the way a climax step would. The ramp limiter caps a
	// single step to maxRampStep, so it is disabled here: this test is about
	// the wind-down, not about how fast the level may climb.
	s.mu.Lock()
	s.rampStep = 0
	s.mu.Unlock()
	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.95}})

	// Now the second one lands.
	s.mu.Lock()
	s.orgasms = 2
	s.mu.Unlock()
	if got := s.Progress().DutyPeak; got < 0.5 {
		t.Fatalf("precondition: the level should be high, duty peak %.2f", got)
	}

	res := s.windDown("goal met")

	if res.Action.Type != ActionSetIntensity {
		t.Errorf("wind-down action = %q, want set_intensity", res.Action.Type)
	}
	if lvl := num(res.Action.Params, "level"); lvl != 0 {
		t.Errorf("wind-down set the level to %.2f, want 0", lvl)
	}
}

// IT IS NOT A SAFEWORD. Meeting the goal is completion, not an emergency:
// the session stays open so the user can say what they want next, and the
// machine is not vented out from under them.
func TestMeetingTheGoalDoesNotEndTheSession(t *testing.T) {
	s := goalSession(t, "two orgasms", 2)
	s.windDown("goal met")

	if s.Done() {
		t.Error("meeting the goal ended the session; that is what a safeword does")
	}
}

// And a session still short of the goal is not wound down.
func TestAShortfallIsNotWoundDown(t *testing.T) {
	s := goalSession(t, "two orgasms", 1)
	s.mu.Lock()
	met := s.goalMetLocked()
	s.mu.Unlock()
	if met {
		t.Error("one of two orgasms was treated as meeting the goal")
	}
}
