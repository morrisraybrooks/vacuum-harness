package harness

import (
	"testing"
	"time"
)

func freePlaySession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	return NewGameSession("t", "two orgasms", free, nil, NewLogExecutor(10), "")
}

// THE ARC NEVER MOVED.
//
// needReplan was set on the first turn and then only when the Monitor
// returned "replan". In a live five-turn free-play session the Monitor said
// "continue — calm turn, plan holding" every single turn, so the opening
// warm-up plan governed the whole session:
//
//	TURN 1  phase="tease" intensity=0.30  note=start low so they're melting...
//	TURN 5  phase="tease" intensity=0.30  note=start low so they're melting...
//
// The turn-1 note, still there at turn 5. Both orgasms were delivered at 30%
// because target_intensity is the ceiling and it never rose. The planner's
// own prompt tells it to "raise target_intensity gradually across phases
// toward the goal" — it was simply never asked again.

// A plan that has just been made is not stale.
func TestAFreshPlanIsNotStale(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 120}
	s.planSetAt = time.Now()
	s.eventsAtPlan = 0
	stale := s.planStaleLocked()
	s.mu.Unlock()

	if stale {
		t.Error("a plan made just now was reported stale")
	}
}

// THE PLANNER SAYS HOW LONG ITS PHASE SHOULD LAST. Once that budget is
// spent the arc is due to move, whatever the Monitor thinks of the turn.
func TestAPlanIsStaleOnceItsPhaseBudgetIsSpent(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 120}
	s.planSetAt = time.Now().Add(-121 * time.Second)
	stale := s.planStaleLocked()
	s.mu.Unlock()

	if !stale {
		t.Error("a 120s phase that began 121s ago was not reported stale")
	}
}

// A COUNTED ORGASM IS A MATERIAL CHANGE. Whatever the plan was aiming at,
// it is not aiming at it any more.
func TestAnOrgasmMakesThePlanStale(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 600}
	s.planSetAt = time.Now()
	s.eventsAtPlan = 0
	s.mu.Unlock()

	s.applyEvents([]string{"orgasm"})

	s.mu.Lock()
	stale := s.planStaleLocked()
	s.mu.Unlock()
	if !stale {
		t.Error("an orgasm was counted and the plan was still considered current")
	}
}

// So is an edge.
func TestAnEdgeMakesThePlanStale(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 600}
	s.planSetAt = time.Now()
	s.eventsAtPlan = 0
	s.mu.Unlock()

	// An edge is only credited at a believable intensity now; see
	// creditEdgeLocked. The behaviour under test — a counted edge makes
	// the plan stale — is unchanged.
	s.duty.Level(time.Unix(0, 0), 0.5)
	s.beginTurn()
	s.applyEvents([]string{"edge"})

	s.mu.Lock()
	stale := s.planStaleLocked()
	s.mu.Unlock()
	if !stale {
		t.Error("an edge was counted and the plan was still considered current")
	}
}

// A MODEL THAT OMITS approx_seconds MUST NOT FREEZE THE SESSION FOREVER.
// With no budget to spend, a turn count has to bound it, or a plan with
// ApproxSeconds 0 is immortal — which is the bug, restated.
func TestAPlanWithNoStatedLengthStillGoesStale(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3} // ApproxSeconds unset
	s.planSetAt = time.Now()
	s.eventsAtPlan = 0
	s.turnsSincePlan = maxTurnsPerPlan
	stale := s.planStaleLocked()
	s.mu.Unlock()

	if !stale {
		t.Errorf("a plan with no stated length survived %d turns", maxTurnsPerPlan)
	}
}

// And the ceiling the user set is never re-raised by a refresh. This is the
// one thing a more eager replan must not loosen.
func TestRefreshingTheArcNeverRaisesTheUsersLimit(t *testing.T) {
	s := freePlaySession(t)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, LimitIntensity: 0.4}
	s.mu.Unlock()

	// tightest is what the replan path applies; a looser new limit loses.
	if got := tightest(0.4, 0.9); got != 0.4 {
		t.Errorf("tightest(0.4, 0.9) = %.2f, want 0.40 — a refresh raised the user's ceiling", got)
	}
	if got := tightest(0.4, 0.2); got != 0.2 {
		t.Errorf("tightest(0.4, 0.2) = %.2f, want 0.20 — the user could not lower it", got)
	}
}
