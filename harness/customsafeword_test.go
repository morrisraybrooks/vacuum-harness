package harness

import (
	"context"
	"strings"
	"testing"
)

// A SAFEWORD YOU CHOOSE IS THE ONE YOU WILL REMEMBER UNDER PRESSURE.
//
// The machine asked for a safeword from the first session and could not
// honour one: only red, stop, safeword and halt ever worked. Being asked
// to name a word, naming it, and having it ignored is worse than never
// being asked, because it teaches you to trust a thing that is not there.
func TestACustomSafewordStopsTheSession(t *testing.T) {
	s := &Session{}
	s.SetSafeword("purple")

	if !s.isStopFor("purple") {
		t.Error("the chosen safeword did not stop the session")
	}
	if !s.isStopFor("PURPLE!") {
		t.Error("case and punctuation defeated the chosen safeword")
	}
	if !s.isStopFor("okay purple im done") {
		t.Error("the safeword inside a sentence was missed")
	}
}

// THE BUILT-IN WORDS NEVER GO AWAY. Choosing "purple" must not disarm
// "red": under real distress a person reaches for whatever is nearest, and
// the words everyone knows have to keep working.
func TestAChosenSafewordDoesNotDisarmTheBuiltInOnes(t *testing.T) {
	s := &Session{}
	s.SetSafeword("purple")

	for _, w := range []string{"red", "stop", "halt", "safeword"} {
		if !s.isStopFor(w) {
			t.Errorf("%q stopped working once a safeword was chosen", w)
		}
	}
}

// AND SETTING ONE MUST NOT FIRE IT.
//
// This is the bug that ended a live session today. Typing "Safeword is
// stop." contains both "safeword" and "stop" as whole words, so the act of
// answering the machine's own question halted the machine. Registering a
// word is a declaration, not a use of it.
func TestNamingASafewordDoesNotTriggerIt(t *testing.T) {
	s := &Session{}

	if got := s.SetSafewordFromText("my safeword is purple"); got != "purple" {
		t.Fatalf("SetSafewordFromText = %q, want purple", got)
	}
	if s.Safeword() != "purple" {
		t.Errorf("Safeword() = %q, want purple", s.Safeword())
	}
}

// A SAFEWORD THAT IS ALREADY A STOP WORD IS REFUSED, not silently stored.
// "my safeword is stop" leaves the built-ins alone and reports that nothing
// was set, so the console can say so rather than implying a choice was made.
func TestAStopWordCannotBeChosenAsTheSafeword(t *testing.T) {
	s := &Session{}

	if got := s.SetSafewordFromText("my safeword is stop"); got != "" {
		t.Errorf("SetSafewordFromText = %q, want empty for a built-in word", got)
	}
	if s.Safeword() != "" {
		t.Errorf("a built-in word was stored as the chosen safeword: %q", s.Safeword())
	}
	// And "stop" still stops, because it always did.
	if !s.isStopFor("stop") {
		t.Error("stop stopped working")
	}
}

// ENCOURAGEMENT STILL DOES NOT HALT. The negation guard must survive.
func TestDontStopStillDoesNotStop(t *testing.T) {
	s := &Session{}
	s.SetSafeword("purple")

	for _, phrase := range []string{"dont stop", "do not stop", "never stop"} {
		if s.isStopFor(phrase) {
			t.Errorf("%q halted the session", phrase)
		}
	}
}

// A SESSION WITH NO CHOSEN WORD BEHAVES EXACTLY AS BEFORE.
func TestWithNoChosenSafewordNothingChanges(t *testing.T) {
	s := &Session{}

	if !s.isStopFor("red") {
		t.Error("red stopped working")
	}
	if s.isStopFor("purple") {
		t.Error("an unchosen word halted the session")
	}
}

// THE LIVE PATH IS WHERE THIS HAS TO WORK.
//
// Session.Send checks for a safeword before any model is consulted and
// before anything is driven. A declaration has to be read there too, and
// read FIRST, or the act of naming a word halts the machine.
func TestSendRegistersASafewordWithoutStopping(t *testing.T) {
	rec := &recExec{}
	m := NewManager(nil, func() Executor { return rec }, "")
	s := m.Create("test the safeword")

	turn, err := s.Send(context.Background(), "my safeword is purple")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if s.Done() {
		t.Fatal("naming a safeword ended the session")
	}
	if s.Safeword() != "purple" {
		t.Fatalf("Safeword() = %q, want purple", s.Safeword())
	}
	if !strings.Contains(strings.ToLower(turn.Text), "purple") {
		t.Errorf("the machine did not confirm the word: %q", turn.Text)
	}
	if len(rec.acts) != 0 {
		t.Errorf("naming a safeword drove the machine: %d action(s)", len(rec.acts))
	}
}

// AND THEN THE CHOSEN WORD STOPS IT, through the same path as "red".
func TestSendStopsOnTheChosenSafeword(t *testing.T) {
	rec := &recExec{}
	m := NewManager(nil, func() Executor { return rec }, "")
	s := m.Create("test the safeword")

	if _, err := s.Send(context.Background(), "my safeword is purple"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	before := len(rec.acts)

	if _, err := s.Send(context.Background(), "purple"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !s.Done() {
		t.Fatal("the chosen safeword did not stop the session")
	}
	// Nothing driven but the vent.
	for _, a := range rec.acts[before:] {
		if isStimulation(a) {
			t.Errorf("the machine was stimulated after the safeword: %v", a.Type)
		}
	}
}

// THE BUG THAT ENDED A LIVE SESSION: answering the machine's own question
// with a built-in word must not halt it mid-sentence. It is a declaration,
// so it is refused as a choice — and the session carries on.
func TestNamingStopAsYourSafewordDoesNotEndTheSession(t *testing.T) {
	rec := &recExec{}
	m := NewManager(nil, func() Executor { return rec }, "")
	s := m.Create("test the safeword")

	turn, err := s.Send(context.Background(), "Safeword is stop.")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if s.Done() {
		t.Fatal("answering the safeword question ended the session")
	}
	if !strings.Contains(strings.ToLower(turn.Text), "stop") {
		t.Errorf("the machine did not explain itself: %q", turn.Text)
	}
}
