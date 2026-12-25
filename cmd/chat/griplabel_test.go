package main

import (
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/harness"
)

// A GRIP FAILURE MUST CARRY ITS OWN STYLING.
//
// NOTE ON THIS TEST: the first version asserted only that the class was not
// "unknown" and that the label mentioned the grip. Both passed before any
// implementation existed, because endingLabel defaults cls to "finished" and
// label to the raw reason string — which is literally "grip failure". A test
// that passes before the code is a finding about the test. It now asserts
// the thing that actually matters: a distinct, fault-coloured class.
func TestAGripFailureIsLabelledAndRed(t *testing.T) {
	class, label := endingLabel(chatOutcome{Reason: harness.EndGripFailure})
	if !strings.Contains(strings.ToLower(label), "grip") {
		t.Errorf("label = %q, want it to mention the grip", label)
	}
	switch class {
	case "distress", "fault", "grip":
		// A red, fault-coloured class. Good.
	default:
		t.Errorf("class = %q; a grip failure needs fault styling, not the default", class)
	}
}

// AND IT MUST NOT READ AS A CLEAN FINISH. The lost-game bug earlier tonight
// was exactly this: a real outcome rendered in the same green as a win.
func TestAGripFailureDoesNotLookLikeAFinish(t *testing.T) {
	class, _ := endingLabel(chatOutcome{Reason: harness.EndGripFailure})
	if finished, _ := endingLabel(chatOutcome{Reason: harness.EndFinished}); class == finished {
		t.Errorf("a grip failure shares the %q styling with a clean finish", class)
	}
}
