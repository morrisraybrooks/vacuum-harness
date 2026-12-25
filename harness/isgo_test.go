package harness

import "testing"

// THE PLANNING STAGE WOULD NOT END.
//
// The session leaves planning only when the model returns "ready": true.
// Across live runs the model kept interrogating instead — asking for a
// safeword and for preferences on every one of five turns, after the user
// had already said "Go." Every turn came back ACTIONS: none, nothing ran,
// and the climax floor never armed because it is gated on having left
// planning. The Converse prompt already tells it to set ready on "go",
// "start", "I'm ready", "do it"; it did not.
//
// The user saying go IS the agreement the planning stage exists to reach,
// so it is read here rather than asked of the model.
func TestClearGoSignalsAreRecognised(t *testing.T) {
	for _, s := range []string{
		"Go.",
		"go",
		"Yes, two. Don't stop after the first one. Go.",
		"start",
		"let's go",
		"lets go",
		"I'm ready",
		"im ready",
		"ready",
		"do it",
		"begin",
		"GO!",
		"ok go",
	} {
		if !isGo(s) {
			t.Errorf("isGo(%q) = false, want true", s)
		}
	}
}

// IT MUST NOT FIRE ON ORDINARY TALK. A false positive here starts the
// machine while the user is still discussing what they want.
func TestOrdinaryTalkIsNotAGoSignal(t *testing.T) {
	for _, s := range []string{
		"I'm going to tell you what I want first",
		"how long is this going to take",
		"I want two orgasms tonight. That's the goal: make me come twice.",
		"not yet",
		"wait",
		"hold on",
		"what are my options",
		"my safeword is red",
		"nothing too intense",
		"",
		"I was ready an hour ago but let's talk limits first",
	} {
		if isGo(s) {
			t.Errorf("isGo(%q) = true, want false", s)
		}
	}
}

// A SAFEWORD IS NEVER A GO SIGNAL, whatever else is in the sentence.
func TestAStopIsNeverAGoSignal(t *testing.T) {
	for _, s := range []string{
		"stop",
		"red",
		"go back, stop",
		"stop, I'm not ready",
	} {
		if isGo(s) {
			t.Errorf("isGo(%q) = true on a stop signal", s)
		}
	}
}

// And "don't go" is the phrase that uses the word and means its opposite.
func TestNegatedGoIsNotAGoSignal(t *testing.T) {
	for _, s := range []string{"don't go", "dont go yet", "do not go", "don't start yet"} {
		if isGo(s) {
			t.Errorf("isGo(%q) = true, want false", s)
		}
	}
}

// --- the session actually leaves planning on it -----------------------------

func TestSayingGoLeavesThePlanningStage(t *testing.T) {
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", "two orgasms", free, nil, NewLogExecutor(10), "")

	if !s.Planning() {
		t.Fatal("precondition: a session starts in the planning stage")
	}

	s.mu.Lock()
	s.leaveplanningIfToldLocked("Yes, two. Don't stop after the first one. Go.")
	s.mu.Unlock()

	if s.Planning() {
		t.Error(`the user said "Go." and the session was still in the planning stage`)
	}
}

func TestOrdinaryTalkKeepsThePlanningStage(t *testing.T) {
	var free Game
	for _, g := range Games {
		if g.Key == "free" {
			free = g
		}
	}
	s := NewGameSession("t", "", free, nil, NewLogExecutor(10), "")

	s.mu.Lock()
	s.leaveplanningIfToldLocked("I want two orgasms tonight, but let's talk about limits first")
	s.mu.Unlock()

	if !s.Planning() {
		t.Error("ordinary planning talk ended the planning stage")
	}
}
