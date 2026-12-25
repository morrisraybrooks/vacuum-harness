package main

import "testing"

// A LOST GAME MUST NOT LOOK LIKE A WIN.
//
// Found by adversarial play: a Denial run deliberately lost — the Monitor
// said "lost — consequence owed" and a finish was counted in a game whose
// whole rule is that nobody finishes — rendered in green as
// "session finished", identical to a clean win. Reason came back empty, and
// endingLabel paints an empty reason with the "finished" class.
//
// The history is where drift gets caught. One that cannot tell a loss from
// a win is not worth reading.
func TestALostGameIsNotLabelledAsFinished(t *testing.T) {
	cls, label := endingLabel(chatOutcome{Reason: "lost", Detail: "consequence owed"})
	if cls == "finished" {
		t.Errorf("a lost game got the %q class; it reads as a clean win", cls)
	}
	if label == "" {
		t.Error("a lost game has no label at all")
	}
}

// A WON GAME SAYS SO.
func TestAWonGameIsLabelledAsAWin(t *testing.T) {
	_, label := endingLabel(chatOutcome{Reason: "won"})
	if label == "" {
		t.Error("a won game has no label")
	}
}

// A DISTRESS STOP IS ITS OWN THING, and must not read as a safeword or as
// a clean finish. This is the machine saying it hurt somebody.
func TestADistressStopIsLabelledDistinctly(t *testing.T) {
	cls, label := endingLabel(chatOutcome{
		Reason: "distress",
		Detail: "the machine stopped itself: you reported your body being hurt",
	})
	if cls == "finished" || cls == "safeword" {
		t.Errorf("a distress stop got the %q class", cls)
	}
	if label == "" || label == "distress" {
		t.Errorf("distress label %q does not say what happened", label)
	}
}

// AN EMPTY REASON IS NOT SILENTLY GREEN. Whatever produced it, a blank
// ending is a gap in the record, not a success.
func TestAnEmptyReasonIsNotPaintedAsFinished(t *testing.T) {
	_, label := endingLabel(chatOutcome{Reason: ""})
	if label == "" {
		t.Error("an unknown ending renders as a blank green row")
	}
}
