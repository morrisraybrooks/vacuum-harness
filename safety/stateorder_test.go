package safety

import "testing"

// THE STATE GUARD WAS A STRING COMPARISON.
//
//	if newState > a.state {
//		a.state = newState
//	}
//
// SafetyState is a string type, so ">" sorted alphabetically:
//
//	critical < emergency < normal < warning
//
// A guard meant to escalate only did close to the opposite. It BLOCKED
// every rise into critical or emergency, and ALLOWED emergency and critical
// to fall back to normal on their own. The guardian could not reach its two
// most serious states, and could leave them silently.
func TestEscalationReachesCriticalAndEmergency(t *testing.T) {
	rises := []struct{ from, to SafetyState }{
		{SafetyStateNormal, SafetyStateWarning},
		{SafetyStateNormal, SafetyStateCritical},
		{SafetyStateNormal, SafetyStateEmergency},
		{SafetyStateWarning, SafetyStateCritical},
		{SafetyStateWarning, SafetyStateEmergency},
		{SafetyStateCritical, SafetyStateEmergency},
	}
	for _, r := range rises {
		if !isWorse(r.to, r.from) {
			t.Errorf("%s -> %s is an escalation and was refused", r.from, r.to)
		}
	}
}

// AND NOTHING MAY FALL BACK ON ITS OWN. Recovery is a deliberate act
// elsewhere, not something a routine check does by assignment.
func TestNoStateSilentlyDeEscalates(t *testing.T) {
	falls := []struct{ from, to SafetyState }{
		{SafetyStateEmergency, SafetyStateNormal},
		{SafetyStateEmergency, SafetyStateWarning},
		{SafetyStateEmergency, SafetyStateCritical},
		{SafetyStateCritical, SafetyStateNormal},
		{SafetyStateCritical, SafetyStateWarning},
		{SafetyStateWarning, SafetyStateNormal},
	}
	for _, f := range falls {
		if isWorse(f.to, f.from) {
			t.Errorf("%s -> %s is a de-escalation and was allowed", f.from, f.to)
		}
	}
}

// A state is never worse than itself, or the guardian would re-emit a state
// change on every check.
func TestAStateIsNotWorseThanItself(t *testing.T) {
	for _, s := range []SafetyState{
		SafetyStateNormal, SafetyStateWarning, SafetyStateCritical, SafetyStateEmergency,
	} {
		if isWorse(s, s) {
			t.Errorf("%s was reported worse than itself", s)
		}
	}
}

// An unrecognised state must not outrank a real one. A typo must not be
// able to park the guardian above emergency or below normal.
func TestAnUnknownStateDoesNotOutrankRealOnes(t *testing.T) {
	bogus := SafetyState("zzz_unknown")
	if isWorse(bogus, SafetyStateNormal) {
		t.Error("an unknown state escalated above normal")
	}
	if !isWorse(SafetyStateWarning, bogus) {
		t.Error("a real warning could not rise above an unknown state")
	}
}
