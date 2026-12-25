package harness

import (
	"testing"
	"time"
)

// --- reading the number out of the goal -------------------------------------

func TestTheGoalsOrgasmCountIsRead(t *testing.T) {
	cases := map[string]int{
		"I want two orgasms tonight. That's the goal: make me come twice.": 2,
		"make me come twice":       2,
		"two orgasms":              2,
		"2 orgasms":                2,
		"give me 3 orgasms":        3,
		"I want one orgasm":        1,
		"make me come":             1,
		"I want to come":           1,
		"make me have an orgasm":   1,
		"just relax me, no finish": 0,
		"edge me all night":        0,
		"":                         0,
	}
	for goal, want := range cases {
		if got := goalClimaxTarget(goal); got != want {
			t.Errorf("goalClimaxTarget(%q) = %d, want %d", goal, got, want)
		}
	}
}

// A goal asking NOT to finish must never arm the floor. This is the case
// where getting it wrong drives a machine at somebody who asked it not to.
func TestAGoalThatAsksForNoOrgasmDoesNotArmTheFloor(t *testing.T) {
	for _, goal := range []string{
		"edge me all night, no orgasm",
		"deny me",
		"no orgasms tonight",
		"ruin me, don't let me come",
	} {
		if got := goalClimaxTarget(goal); got != 0 {
			t.Errorf("goalClimaxTarget(%q) = %d, want 0 — the floor would arm against a denial goal", goal, got)
		}
	}
}

// --- when the floor applies -------------------------------------------------

func armedSession(t *testing.T, goal string, orgasms int) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", goal, free, nil, NewLogExecutor(10), "")
	s.mu.Lock()
	s.planning = false // the user has said to begin
	s.orgasms = orgasms
	s.mu.Unlock()
	return s
}

// THE WHOLE POINT: the count is short of the number and the user has said
// go, so the session must be driving for a finish — not asking the model
// nicely to consider it.
func TestTheFloorAppliesWhenTheCountIsShort(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if !due {
		t.Error("goal of two, none delivered, user ready — the floor did not apply")
	}
}

// AND IT STOPS THE MOMENT THE NUMBER IS MET. Asking for two and being given
// eight is the failure this must not cause.
func TestTheFloorStopsOnceTheNumberIsMet(t *testing.T) {
	s := armedSession(t, "two orgasms", 2)
	s.mu.Lock()
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if due {
		t.Error("the goal of two was met and the floor still applied")
	}
}

// Nothing is forced while the arc is still being agreed.
func TestTheFloorDoesNotApplyDuringPlanning(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.planning = true
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if due {
		t.Error("the floor applied during the planning stage, before the user had said to begin")
	}
}

// A goal with no finish in it never arms the floor.
func TestTheFloorDoesNotApplyWithoutAStatedFinish(t *testing.T) {
	s := armedSession(t, "edge me all night, no orgasm", 0)
	s.mu.Lock()
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if due {
		t.Error("the floor armed against a goal that asked for no orgasm")
	}
}

// --- what the floor does, and what it must never do -------------------------

// It raises the plan to climax and to at least the floor intensity.
func TestTheFloorForcesClimaxAndRaisesIntensity(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.30, ApproxSeconds: 120}
	s.applyClimaxFloorLocked()
	got := s.plan
	s.mu.Unlock()

	if got.Phase != "climax" {
		t.Errorf("phase = %q, want climax", got.Phase)
	}
	if got.TargetIntensity < climaxIntensityFloor {
		t.Errorf("target_intensity = %.2f, want at least %.2f", got.TargetIntensity, climaxIntensityFloor)
	}
}

// IT NEVER LOWERS A PLAN THAT IS ALREADY MORE COMMITTED. A floor is a floor.
func TestTheFloorNeverLowersAnAlreadyHigherPlan(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "climax", TargetIntensity: 0.95}
	s.applyClimaxFloorLocked()
	got := s.plan.TargetIntensity
	s.mu.Unlock()

	if got < 0.95 {
		t.Errorf("the floor lowered an already higher plan: %.2f", got)
	}
}

// THE USER'S OWN CEILING STILL WINS. They said never above 0.4; a code floor
// of 0.7 must not quietly undo that.
func TestTheUsersLimitBeatsTheFloor(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.2, LimitIntensity: 0.4}
	s.applyClimaxFloorLocked()
	got := s.plan
	s.mu.Unlock()

	if got.TargetIntensity > 0.4 {
		t.Errorf("target_intensity = %.2f, above the user's stated limit of 0.40", got.TargetIntensity)
	}
	if got.LimitIntensity != 0.4 {
		t.Errorf("the user's limit was changed to %.2f", got.LimitIntensity)
	}
}

// AND SO DOES THE GAME'S CEILING. No shipped game currently sits below the
// floor, so this uses a synthetic one rather than skipping: an untested
// clamp on a machine that applies pressure is not a tested clamp.
func TestTheGameCeilingBeatsTheFloor(t *testing.T) {
	gentle := Game{
		Key:              "synthetic_gentle",
		Title:            "Gentle",
		Objective:        "stay low",
		IntensityCeiling: 0.35,
	}
	if gentle.IntensityCeiling >= climaxIntensityFloor {
		t.Fatal("precondition: the synthetic ceiling must be below the floor")
	}

	s := NewGameSession("t", "two orgasms", gentle, nil, NewLogExecutor(10), "")
	s.mu.Lock()
	s.planning = false
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.2}
	s.applyClimaxFloorLocked()
	got := s.plan.TargetIntensity
	s.mu.Unlock()

	if got > gentle.IntensityCeiling {
		t.Errorf("target_intensity = %.2f, above the game ceiling of %.2f", got, gentle.IntensityCeiling)
	}
	if got != gentle.IntensityCeiling {
		t.Errorf("target_intensity = %.2f, want the ceiling %.2f", got, gentle.IntensityCeiling)
	}
}

// THE REAL ENFORCEMENT IS UNTOUCHED. cap() is what execCapped actually
// applies, and the floor must not have loosened it: the plan is intent, cap
// is the boundary.
func TestTheFloorDoesNotLoosenTheRealCap(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.2, LimitIntensity: 0.4}
	s.applyClimaxFloorLocked()
	s.mu.Unlock()

	if got := s.cap(); got > 0.4 {
		t.Errorf("cap() = %.2f after the floor applied, above the user's 0.40 limit", got)
	}
}

// A plan that should be at climax and is not is stale, so the refresh path
// reaches it rather than waiting for a phase budget to run out.
func TestANonClimaxPlanIsStaleWhileTheFloorApplies(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, ApproxSeconds: 600}
	s.planSetAt = time.Now()
	s.eventsAtPlan = 0
	s.turnsSincePlan = 0
	stale := s.planStaleLocked()
	s.mu.Unlock()

	if !stale {
		t.Error("a tease plan while the climax floor applies was not considered stale")
	}
}

// THE SAFEWORD STILL STOPS EVERYTHING. This is the one that matters most: a
// floor written in code must not be able to outlast the word that ends the
// session. stopNow is reached before any model or plan is consulted.
func TestTheSafewordStopsASessionWithTheFloorArmed(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.2}
	s.applyClimaxFloorLocked()
	armed := s.plan.Phase == "climax"
	s.mu.Unlock()
	if !armed {
		t.Fatal("precondition: the floor should be armed")
	}

	turn := s.stopNow("user said stop", true)

	if !s.Done() {
		t.Error("the session did not end on a safeword with the floor armed")
	}
	if turn.Text == "" {
		t.Error("the stop produced no acknowledgement")
	}
	// And nothing may rearm it afterwards.
	s.mu.Lock()
	s.applyClimaxFloorLocked()
	phase := s.plan.Phase
	done := s.done
	s.mu.Unlock()
	if !done {
		t.Error("the session came back from done")
	}
	_ = phase
}

// A session that has ended must not be driven by a later refresh either.
func TestADoneSessionIsNotRearmed(t *testing.T) {
	s := armedSession(t, "two orgasms", 0)
	s.stopNow("user said stop", true)

	s.mu.Lock()
	due := s.climaxDueLocked()
	s.mu.Unlock()

	if due {
		t.Error("a stopped session still reports a finish as due")
	}
}
