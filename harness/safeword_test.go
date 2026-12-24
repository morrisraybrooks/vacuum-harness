package harness

import (
	"context"
	"testing"
)

// TestSafewordSurvivesPunctuationAndContext is the regression test for the
// detector. "stop!" is the single most likely thing a person in distress
// types, and an exact whole-string match missed it.
func TestSafewordSurvivesPunctuationAndContext(t *testing.T) {
	mustStop := []string{
		"red", "stop", "RED", "Stop",
		"red!", "stop!", "STOP!", "red.", "Stop.", "stop!!!",
		"stop now", "ok stop", "stop please", "red please",
		"RED. Stop everything.", "I need to stop", "need to stop",
		"stop it", "please stop", "safeword", "red red",
		"  stop  ", "Red?", "STOP STOP STOP",
	}
	for _, s := range mustStop {
		if !isStop(s) {
			t.Errorf("isStop(%q) = false, want true — a missed safeword is the failure that matters", s)
		}
	}
}

// TestSafewordDoesNotFireOnEncouragement: "don't stop" is the one phrase that
// uses the word and means its opposite. Halting on it would be wrong, and
// would teach the user to avoid the word that stops the machine.
func TestSafewordDoesNotFireOnEncouragement(t *testing.T) {
	mustNotStop := []string{
		"don't stop", "dont stop", "do not stop", "never stop",
		"don't stop that feels good", "please don't stop",
		"", "more", "harder", "that's good", "keep going",
		"I was worried you'd stopper early", // 'stop' inside another word
	}
	for _, s := range mustNotStop {
		if isStop(s) {
			t.Errorf("isStop(%q) = true, want false", s)
		}
	}
}

// recExec records every action it is asked to run.
type recExec struct{ acts []Action }

func (r *recExec) Live() bool { return false }
func (r *recExec) Execute(a Action) Result {
	r.acts = append(r.acts, a)
	return Result{Action: a, OK: true, Detail: "rec"}
}

// TestSafewordRunsNoStimulationAndVents is the regression test for the two
// defects that made a caught safeword dangerous: the Monitor ran AFTER the
// Operator had already driven the hardware, and a Monitor stop never reached
// SafeState. A real session answered "red" with eight actions escalating
// 0.1 -> 0.3 and then ended, leaving the pump running.
//
// A safeword must execute NO stimulation and MUST leave the machine safe. It
// must also need no model call: the network is not in the stopping path.
func TestSafewordRunsNoStimulationAndVents(t *testing.T) {
	rec := &recExec{}
	// A nil llm.Client is deliberate: if the safeword path calls the model,
	// this test panics rather than silently depending on the network.
	s := NewSession("t1", "goal", nil, rec, "")
	s.planning = false

	turn, err := s.Send(context.Background(), "stop!")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	for _, a := range rec.acts {
		switch a.Type {
		case ActionSetIntensity, ActionPulse, ActionSetPattern, ActionTens:
			t.Errorf("safeword turn executed stimulation: %s %v", a.Type, a.Params)
		}
	}
	if len(rec.acts) == 0 || rec.acts[len(rec.acts)-1].Type != ActionEndSession {
		t.Errorf("safeword turn did not end with %s (got %v) — the machine is left running",
			ActionEndSession, rec.acts)
	}
	if !s.Done() {
		t.Error("session not marked done after a safeword")
	}
	if w := s.LastWatch(); !w.Safeword || w.Decision != "stop" {
		t.Errorf("watch = %+v, want safeword stop", w)
	}
	if turn.Text == "" {
		t.Error("safeword turn said nothing to the user")
	}
}
