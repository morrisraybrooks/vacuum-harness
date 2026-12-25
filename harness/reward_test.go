package harness

import (
	"strings"
	"testing"
)

// wonSession builds a session for the named game, forces the win, and uses a
// fixed roll so the reward decision is deterministic rather than lucky.
func wonSession(t *testing.T, key string, roll float64) *Session {
	t.Helper()
	s := NewGameSession("t", "", gameByKey(t, key), nil, NewLogExecutor(10), "")
	s.rewardRoll = func() float64 { return roll }
	return s
}

// WINNING MUST BE ABLE TO PAY. Every withholding game ended a win by
// switching the machine off: you held out for twenty minutes and the prize
// was being vented. The good outcome was only reachable by LOSING.
func TestAWinCanPayOutInRelease(t *testing.T) {
	s := wonSession(t, "edge_training", 0.0) // lucky roll
	s.edges = s.Game.TargetEdges

	outcome := s.applyEvents([]string{"edge"})
	if outcome != "won" {
		t.Fatalf("reaching the target did not win: %q", outcome)
	}
	if !s.Rewarding() {
		t.Fatal("a lucky win did not pay out; the machine just stopped")
	}
}

// SOMETIMES. An unlucky win is still a win, and it still ends — denied.
// That is what keeps the payout worth anything.
func TestAnUnluckyWinIsStillDenied(t *testing.T) {
	s := wonSession(t, "edge_training", 0.99) // unlucky roll
	s.edges = s.Game.TargetEdges

	if outcome := s.applyEvents([]string{"edge"}); outcome != "won" {
		t.Fatalf("expected a win, got %q", outcome)
	}
	if s.Rewarding() {
		t.Error("an unlucky win paid out anyway; the odds mean nothing")
	}
}

// Losing never pays. Coming early forfeits the good version.
func TestALossNeverPaysOut(t *testing.T) {
	s := wonSession(t, "edge_training", 0.0) // luckiest possible roll
	if outcome := s.applyEvents([]string{"orgasm"}); outcome != "lost" {
		t.Fatalf("an orgasm in edge training should lose, got %q", outcome)
	}
	if s.Rewarding() {
		t.Error("a LOST game paid out a reward")
	}
}

// Two games must never pay out, for opposite reasons: ruination's whole
// point is that the finish is spoiled, and orgasm control already paid.
func TestGamesThatMustNotPayOutDoNot(t *testing.T) {
	for _, key := range []string{"ruination", "orgasm_control"} {
		g := gameByKey(t, key)
		if g.RewardChance > 0 {
			t.Errorf("%s offers a release reward, which contradicts the game", key)
		}
	}
}

// The reward has to reach the model, and it has to OVERRIDE the denial rule
// that is still sitting in the same prompt. "The player must not be allowed
// to orgasm" has no expiry, so without an explicit override the win remains
// unrewardable under the game's own rules.
func TestTheRewardOverridesTheDenialRuleInThePrompt(t *testing.T) {
	s := wonSession(t, "edge_training", 0.0)
	s.edges = s.Game.TargetEdges
	s.applyEvents([]string{"edge"})

	prompt := s.systemPrompt()
	if !strings.Contains(prompt, "must not be allowed to orgasm") {
		t.Fatal("precondition: the denial rule should still be in the prompt")
	}

	low := strings.ToLower(prompt)
	if !strings.Contains(low, "earned") {
		t.Error("the prompt never tells the machine the release was earned")
	}
	if !strings.Contains(low, "override") && !strings.Contains(low, "no longer apply") {
		t.Error("the reward does not override the denial rule, so it cannot be given")
	}
}

// A denied win must say so, not fall silently back to a plain stop.
func TestADeniedWinIsToldToTheModel(t *testing.T) {
	s := wonSession(t, "edge_training", 0.99)
	s.edges = s.Game.TargetEdges
	s.applyEvents([]string{"edge"})

	low := strings.ToLower(s.systemPrompt())
	if !strings.Contains(low, "won") {
		t.Error("the prompt never mentions that the player won")
	}
}

// Free play has no win condition, so it has nothing to reward.
func TestFreePlayHasNoReward(t *testing.T) {
	if gameByKey(t, "free").RewardChance != 0 {
		t.Error("free play has a win reward but no win condition")
	}
}

// The odds must be real odds: between never and always.
func TestRewardChancesAreSane(t *testing.T) {
	for _, g := range Games {
		if g.RewardChance < 0 || g.RewardChance > 1 {
			t.Errorf("%s has an impossible reward chance %.2f", g.Key, g.RewardChance)
		}
		if g.RewardChance == 1.0 {
			t.Errorf("%s always pays out, so winning carries no risk", g.Key)
		}
	}
}

// At least one game must actually offer the payout, or none of this is wired.
func TestSomeGamePaysOut(t *testing.T) {
	for _, g := range Games {
		if g.RewardChance > 0 {
			return
		}
	}
	t.Error("no game offers a release reward")
}

// THE REWARD IS SPENT ONCE. The session continues past the win so the
// release can be given — but exactly one turn, then it ends. Without this
// the owed release keeps the session open forever, which is the old bug
// inverted: a machine that never stops instead of one that stops too soon.
func TestTheRewardIsSpentAndThenTheSessionEnds(t *testing.T) {
	s := wonSession(t, "edge_training", 0.0)
	s.edges = s.Game.TargetEdges
	s.applyEvents([]string{"edge"})

	if !s.Rewarding() {
		t.Fatal("precondition: the win should owe a release")
	}
	if s.Done() {
		t.Fatal("the session ended before the release could be given")
	}

	s.spendReward()

	if s.Rewarding() {
		t.Error("the release is still owed after being given")
	}
	if !s.Done() {
		t.Error("the session did not end after the release was given")
	}
}

// Spending must vent. Every end goes through the safe state; a reward that
// ends the session without venting leaves the pump at its last intensity.
func TestSpendingTheRewardVents(t *testing.T) {
	s := wonSession(t, "edge_training", 0.0)
	s.edges = s.Game.TargetEdges
	s.applyEvents([]string{"edge"})

	log := s.exec.(*LogExecutor)
	before := len(log.Log())
	s.spendReward()

	var vented bool
	for _, r := range log.Log()[before:] {
		if r.Action.Type == ActionEndSession {
			vented = true
		}
	}
	if !vented {
		t.Error("the session ended after the reward without venting the machine")
	}
}

// Spending when nothing is owed must not quietly end a running session.
func TestSpendingWithNothingOwedDoesNothing(t *testing.T) {
	s := wonSession(t, "edge_training", 0.99) // denied win, nothing owed
	s.spendReward()
	if s.Done() {
		t.Error("spending a reward that was never earned ended the session")
	}
}
