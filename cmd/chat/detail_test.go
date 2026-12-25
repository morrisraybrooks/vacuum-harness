package main

import (
	"strings"
	"testing"
)

// A FAULT THAT WILL NOT SAY WHY IS A FAULT NOBODY CAN FIX.
//
// The Monitor records its reason in Session.endDetail — "continuous draw
// reached 3m43s at 0.85 intensity", in its own words. Nothing ever read it.
// The console said "session ended", the history said "fault", and the one
// sentence explaining which safety rule fired was thrown away.
//
// Three runs were diagnosed by guesswork because of this, and two of those
// guesses were wrong.
func TestAFaultCarriesTheReasonItFired(t *testing.T) {
	out := chatOutcome{Reason: "fault", Detail: "continuous draw reached 5m02s at 0.80 intensity"}
	row := historyRowFor(out)
	if !strings.Contains(row, "continuous draw") {
		t.Errorf("the history row dropped the Monitor's reason: %q", row)
	}
}

// AND AN ORDINARY ENDING STAYS QUIET. A safeword or a finished arc needs no
// explanation, and padding every row with one would bury the faults that do.
func TestAnOrdinaryEndingNeedsNoExplanation(t *testing.T) {
	for _, out := range []chatOutcome{
		{Reason: "safeword", Word: "pineapple"},
		{Reason: "finished"},
		{Reason: "stop button"},
	} {
		if row := historyRowFor(out); strings.Contains(row, "because") {
			t.Errorf("%q ending carried an explanation it did not need: %q", out.Reason, row)
		}
	}
}
