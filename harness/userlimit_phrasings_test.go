package harness

import "testing"

// THE NUMBER THAT DECIDES HOW HARD THIS MACHINE WORKS YOU HAS TO SURVIVE
// BEING SAID OUT LOUD.
//
// "0.8 is my limit" read as no limit at all. The parser only caught "max N"
// and "don't go above N", so the three most natural phrasings — including
// the one the machine's own question invites — returned zero. Zero means no
// ceiling, so the game's own 0.85 applied and a live session reached it
// after the user had said 0.8 in plain words and been told "0.8 it is".
//
// Nothing errored. The console showed 0.85 and only someone who knew what
// they had asked for would see anything wrong.
func TestTheLimitSurvivesHowPeopleActuallySayIt(t *testing.T) {
	cases := []struct {
		text string
		want float64
	}{
		// The ones that were silently dropped.
		{"0.8 is my limit", 0.8},
		{"0.8 is my limit, twenty minutes. Begin.", 0.8},
		{"my limit is 0.8", 0.8},
		{"0.8 limit", 0.8},
		{"limit 0.8", 0.8},
		{"my max is 0.7", 0.7},
		{"keep it at 0.6 or under", 0.6},
		{"nothing over 0.5", 0.5},
		{"stop at 0.65", 0.65},
		{"0.4 is as high as I go", 0.4},
		{"80% is my limit", 0.8},
		{"my limit is 80 percent", 0.8},

		// The ones that already worked, which must keep working.
		{"max 0.8", 0.8},
		{"dont go above 0.8", 0.8},
		{"no more than 0.5", 0.5},
		{"0.3 max", 0.3},
		{"nothing above half", 0.5},
	}
	for _, c := range cases {
		if got := parseUserLimit(c.text); got != c.want {
			t.Errorf("parseUserLimit(%q) = %.2f, want %.2f", c.text, got, c.want)
		}
	}
}

// A SENTENCE WITH NO LIMIT IN IT STATES NO LIMIT. Reading one where none
// was given would latch a ceiling the user never chose, and the latch keeps
// the tightest value for the rest of the session — so a false positive is
// not a harmless guess, it is a session capped by something nobody said.
func TestNoLimitIsReadWhereNoneWasGiven(t *testing.T) {
	for _, text := range []string{
		"",
		"take me up hard",
		"twenty minutes please",
		"two finishes, both on your command",
		"that's got me right there",
		"I want 0.8",     // a target, not a ceiling
		"take me to 0.9", // a target
		"give me everything",
	} {
		if got := parseUserLimit(text); got != 0 {
			t.Errorf("parseUserLimit(%q) = %.2f, want 0", text, got)
		}
	}
}
