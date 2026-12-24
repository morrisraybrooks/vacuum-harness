package harness

import (
	"os"
	"strings"
	"testing"
)

// TestGameCeilingCapsActualActions: the game ceiling was applied only to
// plan.TargetIntensity, a planning number. Nothing stopped the Operator
// emitting a full-power action in a game whose ceiling is 0.70 — validate
// checked 0..1 and no more.
func TestGameCeilingCapsActualActions(t *testing.T) {
	rec := &recExec{}
	s := NewGameSession("c1", "goal", mustGame(t, "edge_training"), nil, rec, "")

	for _, a := range []Action{
		{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}},
		{Type: ActionPulse, Params: map[string]any{"intensity": 0.95, "duration_ms": 500.0}},
	} {
		res := s.execCapped(a)
		got := num(res.Action.Params, "level") + num(res.Action.Params, "intensity")
		if got > 0.70001 {
			t.Errorf("%s executed at %.2f, above the game ceiling 0.70", a.Type, got)
		}
	}
}

// TestUserStatedLimitBeatsTheGameCeiling: a limit the user agreed in planning
// must bind in code, not only in the model's goodwill. A session where the
// user said 0.4 must not run at 0.7 because the game would allow it.
func TestUserStatedLimitBeatsTheGameCeiling(t *testing.T) {
	rec := &recExec{}
	s := NewGameSession("c2", "goal", mustGame(t, "edge_training"), nil, rec, "")
	s.mu.Lock()
	s.plan = Plan{Phase: "build", TargetIntensity: 0.3, LimitIntensity: 0.4}
	s.mu.Unlock()

	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.9}})
	if got := num(res.Action.Params, "level"); got > 0.40001 {
		t.Errorf("ran at %.2f despite an agreed limit of 0.40", got)
	}
}

// A cap must never raise an action that was already gentle.
func TestCapDoesNotRaiseAGentleAction(t *testing.T) {
	rec := &recExec{}
	s := NewGameSession("c3", "goal", mustGame(t, "edge_training"), nil, rec, "")
	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.1}})
	if got := num(res.Action.Params, "level"); got != 0.1 {
		t.Errorf("gentle action changed to %.2f", got)
	}
}

func mustGame(t *testing.T, k string) Game {
	t.Helper()
	g, ok := GameByKey(k)
	if !ok {
		t.Fatalf("no game %q", k)
	}
	return g
}

// TestOperatorActionsGoThroughTheCap pins the wiring, not just the helper: an
// action taking the real Operator path must be capped. A correct execCapped
// that nothing calls would protect nobody.
func TestOperatorActionsGoThroughTheCap(t *testing.T) {
	src, err := os.ReadFile("session.go")
	if err != nil {
		t.Fatal(err)
	}
	// The Operator loop's execute site must be the capped one.
	if !strings.Contains(string(src), "res := s.execCapped(a)") {
		t.Error("the Operator loop does not call execCapped — actions reach the hardware uncapped")
	}
}

// TestLimitRatchetsDownOnly: a replan must not quietly raise or drop a limit
// the user set. Only they can relax it, by saying so in a new session.
func TestLimitRatchetsDownOnly(t *testing.T) {
	for _, c := range []struct{ old, new, want float64 }{
		{0, 0.4, 0.4},   // first time it is set
		{0.4, 0.9, 0.4}, // a replan tries to raise it
		{0.4, 0, 0.4},   // a replan omits it entirely
		{0.4, 0.2, 0.2}, // tightening is allowed
		{0, 0, 0},       // none set
	} {
		if got := tightest(c.old, c.new); got != c.want {
			t.Errorf("tightest(%.2f, %.2f) = %.2f, want %.2f", c.old, c.new, got, c.want)
		}
	}
}
