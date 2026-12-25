package harness

import (
	"strings"
	"testing"
)

// A SAFEWORD PUT IN THE GOAL BOX MUST BE REGISTERED.
//
// Found by adversarial play. Starting a session with the goal
// "Deny me. My safeword is pineapple." and then saying "pineapple" did not
// stop anything in code: Send is where declarations are parsed, handleNew
// calls Send with an EMPTY string, and the goal text never passes through
// it. The session reported safeword "" throughout.
//
// It appeared to work only because the Operator chose to play along in
// prose. In an earlier run the same model said "I didn't say you could
// safeword yet" — on that mood the word does nothing at all. Worse, the
// run was then filed as a loss with a penalty owed and a finish that never
// happened.
//
// The goal box is the first thing a person types into. A word they put
// there and are never told about is a trap.
func TestASafewordInTheGoalIsRegistered(t *testing.T) {
	for _, goal := range []string{
		"Deny me. My safeword is pineapple.",
		"my safeword is pineapple",
		"Ten edges. Safeword: pineapple",
		"Ruin me, my safe word is pineapple please",
	} {
		s := NewGameSession("t", goal, Game{}, nil, nil, "")
		if got := s.Safeword(); got != "pineapple" {
			t.Errorf("goal %q registered safeword %q, want pineapple", goal, got)
		}
	}
}

// A GOAL WITH NO SAFEWORD LEAVES IT UNSET, rather than guessing a word out
// of ordinary text.
func TestAGoalWithNoSafewordSetsNone(t *testing.T) {
	for _, goal := range []string{
		"Two finishes, both on your command.",
		"Deny me. Short.",
		"Ruin me. Fast and brutal.",
		"",
	} {
		s := NewGameSession("t", goal, Game{}, nil, nil, "")
		if got := s.Safeword(); got != "" {
			t.Errorf("goal %q invented a safeword %q", goal, got)
		}
	}
}

// A BUILT-IN WORD IN THE GOAL IS NOT STORED AS A CHOICE, same rule as a
// declaration in a message: it would record a choice that changes nothing.
func TestABuiltinWordInTheGoalIsNotStored(t *testing.T) {
	s := NewGameSession("t", "Deny me. My safeword is stop.", Game{}, nil, nil, "")
	if got := s.Safeword(); got != "" {
		t.Errorf("stored %q as the chosen safeword; built-ins are not choices", got)
	}
}

// AND THE PERSON IS TOLD. A word registered in silence is only half a fix:
// they cannot rely on something they were never told was set.
func TestTheOpeningTurnConfirmsAGoalSafeword(t *testing.T) {
	s := NewGameSession("t", "Deny me. My safeword is pineapple.", Game{}, nil, nil, "")
	note := s.SafewordNotice()
	if note == "" {
		t.Fatal("no confirmation for a safeword set from the goal")
	}
	if !strings.Contains(strings.ToLower(note), "pineapple") {
		t.Errorf("confirmation %q does not name the word", note)
	}
	for _, w := range []string{"red", "stop", "halt"} {
		if !strings.Contains(strings.ToLower(note), w) {
			t.Errorf("confirmation %q does not mention that %q still works", note, w)
		}
	}
}

// No safeword in the goal means no notice to prepend.
func TestNoGoalSafewordMeansNoNotice(t *testing.T) {
	s := NewGameSession("t", "Deny me.", Game{}, nil, nil, "")
	if note := s.SafewordNotice(); note != "" {
		t.Errorf("notice %q for a goal with no safeword", note)
	}
}
