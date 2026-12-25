package harness

import "testing"

// A GAME'S OBJECTIVE IS NOT A NUMBER THE USER ASKED FOR.
//
// NewGameSession substitutes the game's objective in as the Goal when the
// user has not stated one. goalClimaxTarget then mined a count out of that
// prose: edge_training's objective is
//
//	"Bring the player to the brink of orgasm repeatedly and back off,
//	 building edges without letting them finish."
//
// "orgasm" read as a request to finish, no denial phrase matched "without
// letting them finish", and no digit meant it defaulted to one. So an
// EDGING GAME was treated as a request for one orgasm: climaxDueLocked went
// true at the first turn, which arms the climax floor — driving to 0.70 and
// telling the Operator not to back off and not to edge, in the one game
// whose entire point is edging and not finishing.
func TestAnEdgingGameIsNeverAClimaxGoal(t *testing.T) {
	s := NewGameSession("t", "", gameByKey(t, "edge_training"), nil, NewLogExecutor(50), "")
	s.mu.Lock()
	s.planning = false
	target := s.effectiveTargetLocked()
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if target != 0 {
		t.Errorf("edge training has a climax target of %d, want 0", target)
	}
	if due {
		t.Error("the climax floor armed in an edging game")
	}
}

// No shipped game's objective may arm the floor or the gate. The objective
// says what the machine does; only the user says how many.
func TestNoGameObjectiveArmsTheFloor(t *testing.T) {
	for _, g := range Games {
		s := NewGameSession("t", "", g, nil, NewLogExecutor(50), "")
		s.mu.Lock()
		s.planning = false
		target := s.effectiveTargetLocked()
		s.mu.Unlock()

		if target != 0 {
			t.Errorf("game %q derives a climax target of %d from its objective: %q",
				g.Key, target, g.Objective)
		}
	}
}

// A NUMBER THE USER STATES STILL COUNTS, in a game as much as in free play.
func TestAUserStatedNumberStillCounts(t *testing.T) {
	s := NewGameSession("t", "give me two orgasms", gameByKey(t, "edge_training"), nil, NewLogExecutor(50), "")
	s.mu.Lock()
	s.planning = false
	target := s.effectiveTargetLocked()
	s.mu.Unlock()

	if target != 2 {
		t.Errorf("a user-stated goal gave target %d, want 2", target)
	}
}

// And a goal adopted from the user's own first words in free play counts too
// — that is the whole path free play runs on.
func TestAnAdoptedGoalCounts(t *testing.T) {
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", "", free, nil, NewLogExecutor(50), "")
	s.adoptGoal("I want to come twice tonight")
	s.mu.Lock()
	s.planning = false
	target := s.effectiveTargetLocked()
	s.mu.Unlock()

	if target != 2 {
		t.Errorf("an adopted goal gave target %d, want 2", target)
	}
}

// DEFENCE IN DEPTH: that objective's own wording must read as denial, so a
// user who says the same thing is not counted either.
func TestNotLettingThemFinishReadsAsDenial(t *testing.T) {
	for _, g := range []string{
		"building edges without letting them finish",
		"edge me without letting me finish",
		"don't let me finish",
		"dont let me finish",
		"do not let me finish",
		"not letting them finish",
	} {
		if got := goalClimaxTarget(g); got != 0 {
			t.Errorf("goalClimaxTarget(%q) = %d, want 0 — that is a denial", g, got)
		}
	}
}
