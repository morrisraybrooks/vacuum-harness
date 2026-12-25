package main

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
)

// THE CONFIRMATION REACHES THE OPENING TURN.
//
// Arming a safeword from the goal box in silence is only half a fix: a
// person cannot rely on a word nobody told them was set. The notice has to
// be in the first thing they read.
func TestTheOpeningTurnCarriesTheGoalSafewordNotice(t *testing.T) {
	s := harness.NewGameSession("t", "Deny me. My safeword is pineapple.",
		harness.Game{}, nil, nil, "")

	turn := harness.Turn{Text: "So, how hard do you want this?"}
	got := withSafewordNotice(s, turn)

	low := strings.ToLower(got.Text)
	if !strings.Contains(low, "pineapple") {
		t.Errorf("opening turn %q never names the safeword", got.Text)
	}
	if !strings.Contains(got.Text, "So, how hard do you want this?") {
		t.Errorf("opening turn %q lost the machine's own words", got.Text)
	}
}

// AND IT IS SAID ONCE. Repeating it every turn would train the person to
// skim past it.
func TestTheGoalSafewordNoticeIsNotRepeated(t *testing.T) {
	s := harness.NewGameSession("t", "Deny me. My safeword is pineapple.",
		harness.Game{}, nil, nil, "")

	first := withSafewordNotice(s, harness.Turn{Text: "one"})
	if !strings.Contains(strings.ToLower(first.Text), "pineapple") {
		t.Fatal("setup: the first turn should carry the notice")
	}
	second := withSafewordNotice(s, harness.Turn{Text: "two"})
	if strings.Contains(strings.ToLower(second.Text), "pineapple") {
		t.Errorf("the notice repeated on a later turn: %q", second.Text)
	}
}

// A session with no goal safeword is untouched.
func TestATurnWithoutAGoalSafewordIsUnchanged(t *testing.T) {
	s := harness.NewGameSession("t", "Deny me.", harness.Game{}, nil, nil, "")
	in := harness.Turn{Text: "unchanged"}
	if got := withSafewordNotice(s, in); got.Text != "unchanged" {
		t.Errorf("turn text became %q, want it untouched", got.Text)
	}
}
