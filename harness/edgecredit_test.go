package harness

import (
	"testing"
	"time"
)

func nowForTest() time.Time { return time.Unix(0, 0) }

// AN EDGE REPORTED AT NEAR-ZERO INTENSITY IS NOT AN EDGE.
//
// Found by adversarial play: Edge Training was won in two turns. Six "edge"
// events arrived in a single exchange while the machine was running at
// 0.10, and ten edges — the whole win condition — were banked before the
// intensity had been anywhere near a level that could produce one.
//
// The scoreboard is whatever the Operator reports; there is no sensor for
// an edge. That cannot be fixed here. What can be fixed is accepting a
// claim the machine's own duty record contradicts.
func TestAnEdgeBelowTheCredibleLevelIsNotCounted(t *testing.T) {
	s := NewGameSession("t", "edge me", Game{Objective: "edge", TargetEdges: 10},
		nil, NewLogExecutor(40), "")
	s.duty.Level(nowForTest(), 0.05)

	s.applyEvents([]string{"edge"})

	if got := s.Progress().Edges; got != 0 {
		t.Errorf("edges = %d at 0.05 intensity, want 0", got)
	}
}

// AT A CREDIBLE LEVEL IT COUNTS.
func TestAnEdgeAtARealLevelIsCounted(t *testing.T) {
	s := NewGameSession("t", "edge me", Game{Objective: "edge", TargetEdges: 10},
		nil, NewLogExecutor(40), "")
	s.duty.Level(nowForTest(), 0.5)

	s.applyEvents([]string{"edge"})

	if got := s.Progress().Edges; got != 1 {
		t.Errorf("edges = %d at 0.50 intensity, want 1", got)
	}
}

// ONE EDGE PER TURN AT MOST.
//
// Six arrived in one exchange. An edge is minutes of work; a handful of
// them inside a single message is the model filling in a number, not the
// body doing anything.
func TestOnlyOneEdgeIsCreditedPerTurn(t *testing.T) {
	s := NewGameSession("t", "edge me", Game{Objective: "edge", TargetEdges: 10},
		nil, NewLogExecutor(40), "")
	s.duty.Level(nowForTest(), 0.5)

	s.applyEvents([]string{"edge", "edge", "edge", "edge", "edge", "edge"})

	if got := s.Progress().Edges; got != 1 {
		t.Errorf("edges = %d after six claims in one turn, want 1", got)
	}
}

// AND THE NEXT TURN CAN CREDIT ANOTHER.
func TestTheNextTurnCanCreditAnotherEdge(t *testing.T) {
	s := NewGameSession("t", "edge me", Game{Objective: "edge", TargetEdges: 10},
		nil, NewLogExecutor(40), "")
	s.duty.Level(nowForTest(), 0.5)

	s.applyEvents([]string{"edge", "edge"})
	s.beginTurn()
	s.applyEvents([]string{"edge", "edge"})

	if got := s.Progress().Edges; got != 2 {
		t.Errorf("edges = %d over two turns, want 2", got)
	}
}

// ORGASMS ARE NOT GATED, AND THAT IS DELIBERATE.
//
// Suppressing a reported orgasm is the UNSAFE direction: the session drives
// on past something it should have counted. The code's own rule is that
// when the Operator's reporting is loose, the error falls on the side that
// stops. An over-counted orgasm stops the machine; a missed one does not.
func TestAnOrgasmIsCountedEvenAtLowIntensity(t *testing.T) {
	s := NewGameSession("t", "finish me", Game{Objective: "come"},
		nil, NewLogExecutor(40), "")
	s.duty.Level(nowForTest(), 0.02)

	s.applyEvents([]string{"orgasm", "orgasm"})

	if got := s.Progress().Orgasms; got != 2 {
		t.Errorf("orgasms = %d, want 2; gating these is the unsafe direction", got)
	}
}
