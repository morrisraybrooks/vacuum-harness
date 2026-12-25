package harness

import (
	"testing"
	"time"
)

func freeGame(t *testing.T) Game {
	t.Helper()
	for _, g := range Games {
		if g.Key == "free" {
			return g
		}
	}
	t.Fatal("no free play game in the catalog")
	return Game{}
}

// FREE PLAY COULD NOT COUNT, SO IT COULD NOT FOLLOW THROUGH.
//
// applyEvents began:
//
//	if !(s.Game.Objective != "" && s.Game.Key != "free") {
//		return ""
//	}
//
// the same `&& Key != "free"` suppression that used to kill the free-play
// rules block, still sitting on the scoreboard. So in free play no edge and
// no orgasm was ever counted. Asked for two orgasms, the machine delivered
// them and then said "two orgasms, just like you demanded" out of its own
// conversation, with Progress.Orgasms still reading 0. It had no idea
// whether it had met the goal, and a goal of "twice" cannot be followed
// through by a session that cannot count to two.
func TestFreePlayCountsOrgasms(t *testing.T) {
	s := NewGameSession("t", "two orgasms", freeGame(t), nil, NewLogExecutor(10), "")

	s.applyEvents([]string{"orgasm"})
	if got := s.Progress().Orgasms; got != 1 {
		t.Errorf("after one orgasm event, Progress().Orgasms = %d, want 1", got)
	}

	s.applyEvents([]string{"orgasm"})
	if got := s.Progress().Orgasms; got != 2 {
		t.Errorf("after two orgasm events, Progress().Orgasms = %d, want 2", got)
	}
}

// Edges too: the live run executed two `event {edge:true}` actions and the
// edge count stayed at zero.
func TestFreePlayCountsEdges(t *testing.T) {
	s := NewGameSession("t", "", freeGame(t), nil, NewLogExecutor(10), "")

	// SETUP CHANGED, PURPOSE UNCHANGED. This test exists because free play
	// was counting no edges at all. It banked three in ONE call at zero
	// intensity, which creditEdgeLocked now refuses: six such claims in a
	// single exchange were how Edge Training got won in two turns. The
	// behaviour under test — free play credits edges — is unchanged, so
	// the setup now drives them the way a real session does.
	s.duty.Level(time.Unix(0, 0), 0.5)
	for i := 0; i < 3; i++ {
		s.beginTurn()
		s.applyEvents([]string{"edge"})
	}

	if got := s.Progress().Edges; got != 3 {
		t.Errorf("after three edge events, Progress().Edges = %d, want 3", got)
	}
}

// BUT FREE PLAY STILL HAS NO WIN AND NO LOSS. Counting and judging are two
// different things, and conflating them is what suppressed the counter in
// the first place. Free play has no target edge count, no timed win and no
// orgasm-loses rule, so nothing here may declare an outcome.
func TestFreePlayNeverDeclaresAnOutcome(t *testing.T) {
	s := NewGameSession("t", "", freeGame(t), nil, NewLogExecutor(10), "")

	for i := 0; i < 30; i++ {
		if out := s.applyEvents([]string{"edge", "orgasm"}); out != "" {
			t.Fatalf("free play declared outcome %q after %d rounds", out, i+1)
		}
	}
	if got := s.Progress().Outcome; got != "" {
		t.Errorf("free play ended with outcome %q, want none", got)
	}
	if s.Done() {
		t.Error("free play marked itself done")
	}
}

// And a real game must still win on its target, or counting has been fixed
// by breaking the judging.
func TestATargetedGameStillWins(t *testing.T) {
	var edging Game
	for _, g := range Games {
		if g.Key == "edge_training" {
			edging = g
		}
	}
	if edging.TargetEdges <= 0 {
		t.Fatalf("precondition: edge_training has no edge target (%d)", edging.TargetEdges)
	}

	s := NewGameSession("t", "", edging, nil, NewLogExecutor(10), "")

	// One edge per turn, at a credible intensity — see creditEdgeLocked.
	s.duty.Level(time.Unix(0, 0), 0.5)
	var outcome string
	for i := 0; i < edging.TargetEdges; i++ {
		s.beginTurn()
		outcome = s.applyEvents([]string{"edge"})
	}

	if outcome != "won" {
		t.Errorf("reaching %d edges gave outcome %q, want won", edging.TargetEdges, outcome)
	}
}
