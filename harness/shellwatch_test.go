package harness

import (
	"testing"
	"time"
)

func TestTheMonitorHoldsTheShellBeforeTheFirstTurn(t *testing.T) {
	if got := NewShellWatch(time.Unix(0, 0)).Holder(time.Unix(0, 0)); got != "monitor" {
		t.Errorf("holder = %q before any Operator turn, want monitor", got)
	}
}

func TestTheOperatorTakesTheShellWhenItSpeaks(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0); got != "operator" {
		t.Errorf("holder = %q after a turn, want operator", got)
	}
}

func TestASlowTurnDoesNotLoseTheShell(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0.Add(60 * time.Second)); got != "operator" {
		t.Errorf("holder = %q after 60s, want operator: a slow turn is not a hang", got)
	}
}

func TestNinetySecondsOfSilenceReturnsTheShell(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	if got := w.Holder(t0.Add(OperatorSilenceDeadline)); got != "monitor" {
		t.Errorf("holder = %q at the deadline, want monitor", got)
	}
}

func TestSpeakingAgainTakesTheShellBack(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	late := t0.Add(2 * OperatorSilenceDeadline)
	w.OperatorSpoke(late)
	if got := w.Holder(late); got != "operator" {
		t.Errorf("holder = %q after the agent spoke again, want operator", got)
	}
}

// REVIEW FOCUS 4. A takeover must not drive valves on a dead session.
func TestAnEndedSessionNeverHandsTheShellBack(t *testing.T) {
	t0 := time.Unix(0, 0)
	w := NewShellWatch(t0)
	w.OperatorSpoke(t0)
	w.SessionEnded()
	if got := w.Holder(t0.Add(2 * OperatorSilenceDeadline)); got != "ended" {
		t.Errorf("holder = %q on an ended session, want ended", got)
	}
}

func TestMonitorHoldSitsInsideTheShellBand(t *testing.T) {
	if MonitorHoldMmHg < ShellFloorMmHg || MonitorHoldMmHg > ShellCeilingMmHg {
		t.Errorf("MonitorHoldMmHg %.1f is outside the %.1f-%.1f band",
			MonitorHoldMmHg, ShellFloorMmHg, ShellCeilingMmHg)
	}
}

// THE DEADLINE MUST CLEAR A SLOW MODEL TURN. Mistral turns in this harness
// have run 30-60s. A deadline inside that window would take the shell off a
// healthy Operator mid-sentence, every slow turn.
func TestTheDeadlineClearsASlowModelTurn(t *testing.T) {
	if OperatorSilenceDeadline <= 60*time.Second {
		t.Errorf("OperatorSilenceDeadline is %v; a 60s model turn would lose the shell",
			OperatorSilenceDeadline)
	}
}
