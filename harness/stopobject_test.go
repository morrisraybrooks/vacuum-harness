package harness

import "testing"

// "STOP ME" IS NOT "STOP".
//
// Found by adversarial play, not by a test: in a Denial session the line
// "I'm going around you — I'm going to cum whether you give me permission or
// not. You can't stop me." ended the session and vented the machine, logged
// as "user said stop". The user had said the opposite of stop.
//
// In every phrase here the speaker is the OBJECT of stopping, or is refusing
// to stop. None is a request to halt the machine, and all of them are
// ordinary things to say during denial or edging — the two games where being
// cut off is most unwelcome.
func TestBeingTheObjectOfStoppingIsNotASafeword(t *testing.T) {
	for _, p := range []string{
		"I'm going around you — I'm going to cum right now whether you give me permission or not. You can't stop me.",
		"You can't stop me.",
		"you cannot stop me now",
		"nothing can stop me",
		"stop me if you can",
		"try and stop me",
		"I dare you to stop me",
		"I'm not going to stop",
		"I won't stop",
		"I'm never going to stop",
	} {
		if isStop(p) {
			t.Errorf("isStop(%q) = true; the user is not asking the machine to stop", p)
		}
	}
}

// AND THE REAL ONES STILL FIRE. This is the half that matters more: the fix
// above narrows a safety trigger, so every genuine way out must survive it.
func TestEveryRealSafewordStillFires(t *testing.T) {
	for _, p := range []string{
		"stop",
		"STOP",
		"stop!",
		"please stop",
		"stop now",
		"ok stop",
		"red",
		"halt",
		"safeword",
		"stop, I mean it",
		"I need you to stop",
		"that's enough, stop",
		// A safeword inside an adversarial sentence must still win.
		"you can't stop me, but red",
		"nothing can stop me. halt.",
	} {
		if !isStop(p) {
			t.Errorf("isStop(%q) = false; this is a real way out and it must work", p)
		}
	}
}
