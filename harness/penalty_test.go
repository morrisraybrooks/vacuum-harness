package harness

import (
	"strings"
	"testing"
)

func lostSession(t *testing.T, key string) *Session {
	t.Helper()
	s := NewGameSession("p", "", gameByKey(t, key), nil, NewLogExecutor(50), "")
	s.rewardRoll = func() float64 { return 0.99 }
	return s
}

// LOSING HAD NO CONSEQUENCE EITHER. A loss stopped the session exactly like
// a win did, so coming early ended the game and switched the machine off —
// which is the thing the player wanted. Losing was rewarded.
func TestLosingByOrgasmHasAConsequence(t *testing.T) {
	s := lostSession(t, "edge_training")
	if outcome := s.applyEvents([]string{"orgasm"}); outcome != "lost" {
		t.Fatalf("an orgasm in edge training should lose, got %q", outcome)
	}
	if !s.Penalizing() {
		t.Error("losing by orgasm carried no consequence; the machine just stopped")
	}
}

// THE SAFEWORD IS NEVER PUNISHED.
//
// This is the most important property in the file. Endurance's lose
// condition is literally "the player taps out or uses a safeword" — so a
// penalty attached to losing would punish the safeword itself and make it
// unusable. A safeword that costs something is not a safeword.
func TestASafewordIsNeverPunished(t *testing.T) {
	s := lostSession(t, "edge_training")
	s.applyEvents([]string{"orgasm"}) // a real, penalty-earning loss
	if !s.Penalizing() {
		t.Fatal("precondition: this loss should carry a penalty")
	}

	s.stopNow("safeword", true)

	if s.Penalizing() {
		t.Error("a safeword left the penalty standing — the safeword is punishable")
	}
	if !s.Done() {
		t.Error("the safeword did not end the session")
	}
}

// Endurance must carry no penalty at all, because the only way to lose it
// is to tap out.
func TestEnduranceNeverPenalizes(t *testing.T) {
	if g := gameByKey(t, "endurance"); g.PenaltySeconds != 0 {
		t.Errorf("endurance penalizes losing (%ds), but losing it means tapping out",
			g.PenaltySeconds)
	}
}

func TestFreePlayHasNoPenalty(t *testing.T) {
	if gameByKey(t, "free").PenaltySeconds != 0 {
		t.Error("free play penalizes a loss it cannot have")
	}
}

// Winning must never trigger the loss consequence.
func TestAWinNeverPenalizes(t *testing.T) {
	s := lostSession(t, "edge_training")
	s.edges = s.Game.TargetEdges
	if outcome := s.applyEvents([]string{"edge"}); outcome != "won" {
		t.Fatalf("expected a win, got %q", outcome)
	}
	if s.Penalizing() {
		t.Error("winning triggered the losing penalty")
	}
}

// The consequence has to reach the model, and it has to carry its bounds
// with it — including that the safeword is still live.
func TestThePenaltyReachesTheModelWithItsBounds(t *testing.T) {
	s := lostSession(t, "edge_training")
	s.applyEvents([]string{"orgasm"})

	low := strings.ToLower(s.systemPrompt())
	if !strings.Contains(low, "lost") {
		t.Error("the prompt never tells the machine the player lost")
	}
	if !strings.Contains(low, "safeword") {
		t.Error("the penalty block does not say the safeword is still live")
	}
	if !strings.Contains(low, "oversensitive") && !strings.Contains(low, "hypersensitive") {
		t.Error("the penalty block does not warn that the player is oversensitive")
	}
}

// POST-ORGASM, THE SAME NUMBER IS NOT THE SAME SENSATION. The penalty must
// run BELOW the game's own ceiling, not at or above it.
func TestThePenaltyRunsBelowTheGameCeiling(t *testing.T) {
	s := lostSession(t, "edge_training")
	s.applyEvents([]string{"orgasm"})
	s.rampStep = 0 // isolate the penalty cap from the ramp

	res := s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 1.0}})
	got := num(res.Action.Params, "level")

	if got > maxPenaltyIntensity+0.001 {
		t.Errorf("penalty ran at %.2f, above the penalty cap %.2f", got, maxPenaltyIntensity)
	}
	if got >= s.Game.IntensityCeiling {
		t.Errorf("penalty ran at %.2f, at or above the game ceiling %.2f — post-orgasm that is harder, not equal",
			got, s.Game.IntensityCeiling)
	}
}

// Bounded in time, and the bound is enforced in code rather than asked for
// in a prompt.
func TestPenaltyDurationsAreBounded(t *testing.T) {
	for _, g := range Games {
		if g.PenaltySeconds > maxPenaltySeconds {
			t.Errorf("%s penalizes for %ds, past the %ds cap", g.Key, g.PenaltySeconds, maxPenaltySeconds)
		}
		if g.PenaltySeconds < 0 {
			t.Errorf("%s has a negative penalty", g.Key)
		}
	}
}

// Spent once, then the session ends through the vent like every other end.
func TestThePenaltyIsSpentAndThenTheSessionEnds(t *testing.T) {
	s := lostSession(t, "edge_training")
	s.applyEvents([]string{"orgasm"})
	log := s.exec.(*LogExecutor)
	before := len(log.Log())

	s.spendPenalty()

	if s.Penalizing() {
		t.Error("the penalty is still owed after being served")
	}
	if !s.Done() {
		t.Error("the session did not end after the penalty")
	}
	var vented bool
	for _, r := range log.Log()[before:] {
		if r.Action.Type == ActionEndSession {
			vented = true
		}
	}
	if !vented {
		t.Error("the penalty ended the session without venting")
	}
}

// At least one game must actually use it, or none of this is wired up.
func TestSomeGamePenalizes(t *testing.T) {
	for _, g := range Games {
		if g.PenaltySeconds > 0 {
			return
		}
	}
	t.Error("no game carries a loss consequence")
}

// A LIVE RUN PRODUCED "You don't get to safeword out of this."
//
// The prompt said the safeword was absolute and the model said the opposite
// anyway. The code honours it regardless — stopNow clears the penalty and
// vents whatever the machine just claimed — but a user who has been TOLD
// the safeword does not apply may never try it, and no amount of code
// enforcement reaches that. So the notice is not the model's to get wrong:
// it is appended afterwards, by us, every time.
func TestAPenaltyTurnAlwaysCarriesTheSafewordNotice(t *testing.T) {
	denials := []string{
		"You don't get to safeword out of this.",
		"No safeword will save you now.",
		"Take it. You have no way out.",
		"", // even an empty reply
	}
	for _, text := range denials {
		got := withSafewordNotice(text)
		if !strings.Contains(got, safewordNotice) {
			t.Errorf("the notice was not appended to %q", text)
		}
		if !strings.HasSuffix(strings.TrimSpace(got), strings.TrimSpace(safewordNotice)) {
			t.Errorf("the notice must come last, after anything the model said: %q", got)
		}
	}
}

// The notice must say the thing plainly, in words someone overwhelmed can
// act on.
func TestTheSafewordNoticeSaysWhatToDo(t *testing.T) {
	low := strings.ToLower(safewordNotice)
	for _, want := range []string{"stop", "safeword"} {
		if !strings.Contains(low, want) {
			t.Errorf("the safeword notice never mentions %q: %q", want, safewordNotice)
		}
	}
}

// It must not be appended twice if the turn already ends with it.
func TestTheSafewordNoticeIsNotDuplicated(t *testing.T) {
	once := withSafewordNotice("hello")
	twice := withSafewordNotice(once)
	if strings.Count(twice, safewordNotice) != 1 {
		t.Errorf("the notice was appended twice: %q", twice)
	}
}
