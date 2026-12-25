package harness

import (
	"fmt"
	"strings"
	"testing"
)

// THE MONITOR WAS TOLD IT WAS THE ONLY GUARD, SO IT GUARDED TOO EARLY.
//
// Its prompt said "No limit is enforced in code." That is false — the duty
// gate enforces maxContinuousSec. Believing nothing else would catch an
// overrun, the Monitor stopped a session at ~111 seconds of a 300 second
// allowance, with its own reason:
//
//	"continuous run at 0.80 for ~111s is excessive given peak load;
//	 sanatize and rest"
//
// Four Orgasm Control runs died this way. The game needs sustained
// intensity to finish anybody, and the Monitor was ending every run at
// roughly two minutes whatever the configured limit said.
func TestTheMonitorIsToldTheLimitIsEnforced(t *testing.T) {
	p := monitorSystemPrompt()
	if strings.Contains(p, "No limit is enforced in code") {
		t.Error("still claims no limit is enforced — the duty gate enforces one")
	}
	if !strings.Contains(strings.ToLower(p), "enforced in code") {
		t.Error("never tells the Monitor the limit is enforced for it")
	}
}

// THE NUMBER COMES FROM THE CONSTANT, NEVER A TYPED COPY.
//
// Both agent prompts carried a hand-written "180" that went stale the hour
// maxContinuousSec became 300 — the Monitor was then reasoning against a
// number the machine had stopped using. A limit worth stating is worth
// stating from its source.
func TestTheStatedLimitIsTheRealOne(t *testing.T) {
	want := fmt.Sprintf("%.0f seconds", maxContinuousSec)
	for name, p := range map[string]string{
		"monitor": monitorSystemPrompt(),
		"planner": plannerSystemPrompt("two finishes", Plan{}, Progress{}),
	} {
		if !strings.Contains(p, want) {
			t.Errorf("%s prompt does not state the real limit %q", name, want)
		}
		if strings.Contains(p, "180 seconds") && maxContinuousSec != 180 {
			t.Errorf("%s prompt still carries a stale 180", name)
		}
	}
}

// DUTY IS NOT A REASON TO STOP THE PERSON.
//
// "stop" ends the session and vents. Pump duty is a pacing problem and has
// its own answers — ease off, or work a rest into the arc — and the gate
// catches the hard limit regardless. Stopping stays for the person: their
// safeword, their distress, their words.
func TestDutyIsPacingNotAnEmergency(t *testing.T) {
	p := monitorSystemPrompt()
	low := strings.ToLower(p)
	if !strings.Contains(low, "duty alone is not a reason to stop") {
		t.Error("never says that duty alone is not a stop")
	}
	for _, must := range []string{"adapt", "replan"} {
		if !strings.Contains(low, must) {
			t.Errorf("does not offer %q as the duty answer", must)
		}
	}
}
