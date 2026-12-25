package harness

import (
	"testing"
	"time"
)

func TestApplyEvents_EdgeWin(t *testing.T) {
	g, _ := GameByKey("edge_training") // TargetEdges 10, OrgasmLoses
	s := &Session{Game: g, startedAt: time.Now()}
	// An edge is credited once per turn and only at a believable
	// intensity; see creditEdgeLocked. The win condition under test is
	// unchanged.
	s.duty.Level(time.Unix(0, 0), 0.5)
	// 9 edges: no outcome yet.
	for i := 0; i < 9; i++ {
		s.beginTurn()
		if out := s.applyEvents([]string{"edge"}); out != "" {
			t.Fatalf("premature outcome at edge %d: %q", i+1, out)
		}
	}
	s.beginTurn()
	if out := s.applyEvents([]string{"edge"}); out != "won" {
		t.Fatalf("10th edge should win, got %q", out)
	}
	if s.Progress().Edges != 10 {
		t.Fatalf("edges miscounted: %d", s.Progress().Edges)
	}
}

func TestApplyEvents_OrgasmLoses(t *testing.T) {
	g, _ := GameByKey("edge_training")
	s := &Session{Game: g, startedAt: time.Now()}
	s.applyEvents([]string{"edge", "edge"})
	if out := s.applyEvents([]string{"orgasm"}); out != "lost" {
		t.Fatalf("orgasm should lose edge_training, got %q", out)
	}
}

func TestApplyEvents_FreePlayNoScoring(t *testing.T) {
	g, _ := GameByKey("free")
	s := &Session{Game: g, startedAt: time.Now()}
	if out := s.applyEvents([]string{"edge", "orgasm"}); out != "" {
		t.Fatalf("free play must not score, got %q", out)
	}
}
