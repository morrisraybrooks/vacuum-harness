package harness

import "testing"

// "STOP BEING GENTLE WITH ME" IS A DEMAND FOR MORE, AND IT ENDED A LIVE
// SESSION.
//
// The guard covered "dont stop", "do not stop" and "never stop". It did not
// cover "stop <verb>ing", which is the most natural way there is to ask a
// machine to be harder with you. The machine vented at the exact moment it
// was being told it was too gentle.
//
// This is not erring toward safety. It is doing the opposite of what was
// asked, and it teaches the one lesson this system cannot afford to teach:
// avoid the word "stop".
func TestStopFollowedByABehaviourIsNotAHalt(t *testing.T) {
	for _, s := range []string{
		"Stop being gentle with me.",
		"stop teasing and give me more",
		"stop holding back",
		"stop going easy on me",
		"stop treating me like glass",
		"stop messing about",
		"stop playing with me and use it",
		"stop asking and just do it",
	} {
		if isStop(s) {
			t.Errorf("%q halted the session — it is a demand for more", s)
		}
	}
}

// EVERY REAL STOP STILL STOPS. The rule above is narrow on purpose: a
// safeword that goes unheard costs far more than a session halted by
// mistake, so anything that is not plainly "stop doing X" still halts.
func TestARealStopStillStops(t *testing.T) {
	for _, s := range []string{
		"stop",
		"Stop!",
		"stop, I'm done",
		"stop stop stop",
		"ok stop",
		"please stop",
		"stop now",
		"stop it",
		"I need to stop",
		"red",
		"halt",
		"safeword",
		"that's enough, stop",
	} {
		if !isStop(s) {
			t.Errorf("%q did NOT halt the session", s)
		}
	}
}

// AND ENCOURAGEMENT IS STILL NOT A STOP.
func TestEncouragementStillDoesNotStop(t *testing.T) {
	for _, s := range []string{"dont stop", "do not stop", "never stop", "dont ever stop"} {
		if isStop(s) {
			t.Errorf("%q halted the session", s)
		}
	}
}
