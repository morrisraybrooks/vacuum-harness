package harness

import "testing"

// --- reading a limit out of the user's own words ----------------------------

func TestAStatedCeilingIsRead(t *testing.T) {
	cases := map[string]float64{
		"never above 0.4":            0.4,
		"nothing above 0.5":          0.5,
		"no higher than 0.35":        0.35,
		"no more than 0.6":           0.6,
		"max 0.5":                    0.5,
		"maximum 0.45":               0.45,
		"0.3 max":                    0.3,
		"keep it under 0.5":          0.5,
		"don't go past 0.7":          0.7,
		"never above 40%":            0.4,
		"nothing past half":          0.5,
		"keep it under 50 percent":   0.5,
		"nothing past halfway":       0.5,
		"never above 0.4 tonight ok": 0.4,
	}
	for text, want := range cases {
		if got := parseUserLimit(text); got != want {
			t.Errorf("parseUserLimit(%q) = %.2f, want %.2f", text, got, want)
		}
	}
}

// A BARE NUMBER IS A TARGET, NOT A CEILING. The planning prompt invites the
// user to state numbers outright ("0.8 for ten minutes"); reading that as a
// hard limit would cap a session the user was asking to open up.
func TestABareNumberIsNotACeiling(t *testing.T) {
	for _, text := range []string{
		"0.8 for ten minutes",
		"two orgasms tonight",
		"I want 2 orgasms",
		"take me to 0.9",
		"go to full power",
		"I'm ready",
		"",
	} {
		if got := parseUserLimit(text); got != 0 {
			t.Errorf("parseUserLimit(%q) = %.2f, want 0", text, got)
		}
	}
}

// --- which source latches ---------------------------------------------------

func limitSession(t *testing.T) *Session {
	t.Helper()
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	return NewGameSession("t", "two orgasms", free, nil, NewLogExecutor(10), "")
}

// A CEILING THE USER STATED IS PERMANENT. This is the safety half and it
// must not regress: nothing a later plan says may raise it.
func TestAUserStatedCeilingIsNeverRaised(t *testing.T) {
	s := limitSession(t)

	s.mu.Lock()
	s.noteUserLimitLocked("never above 0.4")
	s.mu.Unlock()

	if got := s.UserLimit(); got != 0.4 {
		t.Fatalf("the user's stated ceiling was not recorded: %.2f", got)
	}

	// Every later plan, however loose, is bound by it.
	for _, planLimit := range []float64{0, 0.9, 1.0, 0.75} {
		if got := s.effectiveLimit(planLimit); got != 0.4 {
			t.Errorf("effectiveLimit(%.2f) = %.2f, want 0.40 — the user's ceiling was raised", planLimit, got)
		}
	}
}

// The user may always tighten it further.
func TestAUserCanLowerTheirOwnCeiling(t *testing.T) {
	s := limitSession(t)
	s.mu.Lock()
	s.noteUserLimitLocked("never above 0.6")
	s.noteUserLimitLocked("actually keep it under 0.3")
	s.mu.Unlock()

	if got := s.UserLimit(); got != 0.3 {
		t.Errorf("UserLimit = %.2f, want 0.30", got)
	}
}

// THE TRAP: A LIMIT ONLY THE MODEL ASSERTED MUST NOT LATCH.
//
// limit_intensity is documented as "a hard ceiling the USER set", and
// nothing verified the user said it. The planner populates it on its own —
// observed live at 1.00 with no limit ever stated — and tightest() kept the
// tightest value for the rest of the session, so one spurious low number
// silently capped everything after it with no way back up.
func TestAModelInventedLimitDoesNotLatch(t *testing.T) {
	s := limitSession(t)
	// The user never stated anything.
	if got := s.UserLimit(); got != 0 {
		t.Fatalf("precondition: no user limit, got %.2f", got)
	}

	// Turn 1: the model asserts a tight limit, and it binds for that plan.
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3,
		LimitIntensity: s.effectiveLimitLocked(0.2)}
	current := s.plan.LimitIntensity
	s.mu.Unlock()
	if current != 0.2 {
		t.Errorf("a model limit of 0.20 did not bind for its own plan: %.2f", current)
	}

	// Turn 2: the next plan is settled with that one still in place. It must
	// not be shackled to it. With the old latch this is tightest(0.2, 0.9)
	// and comes back 0.20.
	if got := s.effectiveLimit(0.9); got != 0.9 {
		t.Errorf("effectiveLimit(0.90) = %.2f — a model-invented limit latched", got)
	}
	if got := s.effectiveLimit(0); got != 0 {
		t.Errorf("effectiveLimit(0) = %.2f — a model-invented limit latched", got)
	}
}

// Both sources together: the user's ceiling wins when it is tighter, and the
// model's wins when IT is tighter. Neither may loosen the other.
func TestTheTighterOfBothSourcesBinds(t *testing.T) {
	s := limitSession(t)
	s.mu.Lock()
	s.noteUserLimitLocked("never above 0.5")
	s.mu.Unlock()

	if got := s.effectiveLimit(0.3); got != 0.3 {
		t.Errorf("effectiveLimit(0.30) with a 0.50 user ceiling = %.2f, want 0.30", got)
	}
	if got := s.effectiveLimit(0.8); got != 0.5 {
		t.Errorf("effectiveLimit(0.80) with a 0.50 user ceiling = %.2f, want 0.50", got)
	}
}

// And cap(), which is what execCapped actually enforces, honours it.
func TestTheRealCapHonoursAUserStatedCeiling(t *testing.T) {
	s := limitSession(t)
	s.mu.Lock()
	s.noteUserLimitLocked("never above 0.4")
	s.mu.Unlock()

	if got := s.cap(); got > 0.4 {
		t.Errorf("cap() = %.2f, above the user's stated 0.40", got)
	}
}

// The climax floor must still not breach a user-stated ceiling.
func TestTheClimaxFloorStillRespectsAUserStatedCeiling(t *testing.T) {
	s := limitSession(t)
	s.mu.Lock()
	s.planning = false
	s.noteUserLimitLocked("never above 0.4")
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.2}
	s.applyClimaxFloorLocked()
	got := s.plan.TargetIntensity
	s.mu.Unlock()

	if got > 0.4 {
		t.Errorf("the climax floor pushed intensity to %.2f, above the user's 0.40", got)
	}
}

// THE TRAP, END TO END, THROUGH THE REAL ENFORCEMENT.
//
// The live symptom was a session pinned at phase="climax" intensity=0.20
// with the user having stated no limit at all. One plan carried a
// limit_intensity the model made up, the latch kept it, and cap() held the
// whole session there for good.
func TestASpuriousPlanLimitDoesNotPermanentlyCapTheSession(t *testing.T) {
	s := limitSession(t)

	// Turn 1: the model invents a tight ceiling. The user said nothing.
	s.mu.Lock()
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, LimitIntensity: 0.2}
	s.mu.Unlock()

	if got := s.cap(); got != 0.2 {
		t.Errorf("cap() = %.2f while that plan is current, want 0.20", got)
	}

	// Turn 2: a new plan, with no limit. The session must be free again.
	s.mu.Lock()
	s.plan = Plan{Phase: "climax", TargetIntensity: 0.9,
		LimitIntensity: tightest(s.userLimit, 0)}
	s.mu.Unlock()

	if got := s.cap(); got <= 0.2 {
		t.Errorf("cap() = %.2f after the spurious plan was replaced — the session is still capped", got)
	}
}

// AND THE SAME PATH MUST NOT FREE A CEILING THE USER STATED. Same shape,
// opposite requirement: this is the half that must never regress.
func TestAUserStatedCeilingSurvivesAReplan(t *testing.T) {
	s := limitSession(t)

	s.mu.Lock()
	s.noteUserLimitLocked("never above 0.4")
	s.plan = Plan{Phase: "tease", TargetIntensity: 0.3, LimitIntensity: 0.4}
	s.mu.Unlock()

	// A later plan asks for no limit at all, the way the model usually does.
	s.mu.Lock()
	s.plan = Plan{Phase: "climax", TargetIntensity: 1.0,
		LimitIntensity: tightest(s.userLimit, 0)}
	s.mu.Unlock()

	if got := s.cap(); got > 0.4 {
		t.Errorf("cap() = %.2f after a replan, above the user's stated 0.40", got)
	}
	if got := s.UserLimit(); got != 0.4 {
		t.Errorf("UserLimit = %.2f after a replan, want 0.40", got)
	}
}
