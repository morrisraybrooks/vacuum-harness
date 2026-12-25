package harness

import (
	"strings"
	"testing"
)

func gameByKey(t *testing.T, key string) Game {
	t.Helper()
	for _, g := range Games {
		if g.Key == key {
			return g
		}
	}
	t.Fatalf("no game with key %q", key)
	return Game{}
}

func freeSession(t *testing.T) *Session {
	t.Helper()
	return NewGameSession("t", "", gameByKey(t, "free"), nil, NewLogExecutor(10), "")
}

// THE TAUTOLOGY. Free play used to substitute the game's objective for the
// goal, so the machine was told its goal was "follow the user's own goal" —
// the words, not the thing. It never learned what was actually asked for.
func TestFreePlayDoesNotAdoptItsObjectiveAsTheGoal(t *testing.T) {
	s := freeSession(t)
	if strings.Contains(s.Goal, "no fixed win or lose") {
		t.Errorf("free play took its own objective as the goal: %q", s.Goal)
	}
	if s.Goal != "" {
		t.Errorf("free play should start with no goal until the user states one, got %q", s.Goal)
	}
}

// In free play what the user asks for first IS the goal.
func TestFreePlayAdoptsWhatTheUserAsksForAsTheGoal(t *testing.T) {
	s := freeSession(t)
	s.adoptGoal("I want you to make me have an orgasm.")

	if !strings.Contains(s.Goal, "orgasm") {
		t.Fatalf("the user's request did not become the goal: %q", s.Goal)
	}
	if !strings.Contains(s.systemPrompt(), "make me have an orgasm") {
		t.Error("the user's own words never reached the system prompt")
	}

	// A later message must not overwrite the goal that was set.
	s.adoptGoal("harder")
	if !strings.Contains(s.Goal, "orgasm") {
		t.Errorf("a later message overwrote the goal: %q", s.Goal)
	}
}

// A stated goal always wins over anything the game would supply.
func TestAnExplicitGoalIsKept(t *testing.T) {
	s := NewGameSession("t", "slow and gentle", gameByKey(t, "free"), nil, NewLogExecutor(10), "")
	if s.Goal != "slow and gentle" {
		t.Errorf("explicit goal was replaced: %q", s.Goal)
	}
	s.adoptGoal("something else")
	if s.Goal != "slow and gentle" {
		t.Errorf("adoptGoal overwrote an explicit goal: %q", s.Goal)
	}
}

// Free play's one rule — follow the user's lead — was dead code: the whole
// game block was skipped for key "free", so the rule never reached the model.
func TestFreePlayRulesReachTheModel(t *testing.T) {
	s := freeSession(t)
	s.adoptGoal("make me come")
	prompt := s.systemPrompt()

	if !strings.Contains(prompt, "Follow the user's lead") {
		t.Error("free play's own rule never reaches the system prompt")
	}
	if !strings.Contains(prompt, "Free Play") {
		t.Error("the prompt does not say which game is being played")
	}
}

// THE PERSONA MUST NOT IMPOSE DENIAL. Every withholding game states its own
// denial in its rules; a persona that calls the machine an "edging device"
// applies that to free play too, where nobody asked for it.
func TestTheDefaultPersonaDoesNotImposeDenial(t *testing.T) {
	low := strings.ToLower(defaultPersona)

	// What matters is how the persona DESCRIBES the machine and what it
	// tells it to do by default. A sentence that says "dominant does not
	// mean you withhold" names denial in order to rule it out, which is the
	// point; a device described as an "edging device" imposes it.
	for _, phrase := range []string{"edging device", "denial device", "never let", "deny them"} {
		if strings.Contains(low, phrase) {
			t.Errorf("the default persona imposes denial on every game: contains %q", phrase)
		}
	}
	if !strings.Contains(low, "dominant") {
		t.Error("the persona should stay dominant")
	}
	if !strings.Contains(low, "deliver") {
		t.Error("the persona never tells the machine to deliver")
	}
}

// Dominant AND delivering: the prompt must tell the machine to actually
// finish what the user asked for, not just to sound commanding about it.
func TestFreePlayIsToldToDeliver(t *testing.T) {
	s := freeSession(t)
	s.adoptGoal("make me come")
	low := strings.ToLower(s.systemPrompt())

	if !strings.Contains(low, "deliver") && !strings.Contains(low, "see it through") {
		t.Error("nothing in the free-play prompt tells the machine to deliver the goal")
	}
}

// THE REGRESSION GUARD. Making free play deliver must not make the games
// that are supposed to withhold start delivering.
func TestWithholdingGamesStillWithhold(t *testing.T) {
	cases := map[string]string{
		"edge_training": "must not be allowed to orgasm",
		"denial":        "never give release",
		"ruination":     "Deny the satisfying finish",
	}
	for key, rule := range cases {
		s := NewGameSession("t", "", gameByKey(t, key), nil, NewLogExecutor(10), "")
		prompt := s.systemPrompt()
		if !strings.Contains(prompt, rule) {
			t.Errorf("%s no longer carries its denial rule %q into the prompt", key, rule)
		}
		if strings.Contains(strings.ToLower(prompt), "deliver the orgasm") {
			t.Errorf("%s was told to deliver, which is the opposite of the game", key)
		}
	}
}

// The planner's phase vocabulary had no terminal state: warmup, tease, build,
// edge, cooldown are all ramps or retreats, so no arc could ever finish.
func TestThePlannerHasAPhaseThatCanFinish(t *testing.T) {
	if !strings.Contains(plannerPhases, "climax") {
		t.Errorf("the planner has no terminal phase; vocabulary is %q", plannerPhases)
	}
	for _, p := range []string{"warmup", "tease", "build", "edge", "cooldown"} {
		if !strings.Contains(plannerPhases, p) {
			t.Errorf("the planner lost the %q phase", p)
		}
	}
}
