package harness

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func at(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

// Continuous duty is the thing that loads tissue: an unbroken stretch of the
// pump drawing. Wall-clock session length is a different and much less
// interesting number.
func TestDutyCountsAnUnbrokenRun(t *testing.T) {
	d := &Duty{}
	d.Level(at(0), 0.5)
	if got := d.Continuous(at(90)); got != 90*time.Second {
		t.Errorf("Continuous = %v, want 90s", got)
	}
	if got := d.Total(at(90)); got != 90*time.Second {
		t.Errorf("Total = %v, want 90s", got)
	}
}

// Dropping to zero breaks the run. That is the whole point: 40 minutes with
// pauses is a different load from 40 minutes of continuous draw.
func TestZeroBreaksTheContinuousRunButNotTheTotal(t *testing.T) {
	d := &Duty{}
	d.Level(at(0), 0.5)
	d.Level(at(60), 0) // 60s of draw, then rest
	d.Level(at(120), 0.4)

	if got := d.Continuous(at(150)); got != 30*time.Second {
		t.Errorf("Continuous = %v, want 30s — the rest broke the run", got)
	}
	if got := d.Total(at(150)); got != 90*time.Second {
		t.Errorf("Total = %v, want 90s (60 + 30)", got)
	}
}

func TestRestingPumpAccumulatesNothing(t *testing.T) {
	d := &Duty{}
	if got := d.Continuous(at(600)); got != 0 {
		t.Errorf("Continuous on an idle pump = %v, want 0", got)
	}
	d.Level(at(0), 0.5)
	d.Level(at(10), 0)
	if got := d.Continuous(at(600)); got != 0 {
		t.Errorf("Continuous while resting = %v, want 0", got)
	}
	if got := d.Total(at(600)); got != 10*time.Second {
		t.Errorf("Total = %v, want 10s", got)
	}
}

// A pulse is a bounded burst: it draws for its duration and stops. It must
// count, or a session driven entirely by pulses would report zero duty.
func TestPulsesCountTowardDuty(t *testing.T) {
	d := &Duty{}
	d.Pulse(at(0), 0.4, 15*time.Second)
	d.Pulse(at(20), 0.4, 5*time.Second)
	if got := d.Total(at(30)); got != 20*time.Second {
		t.Errorf("Total = %v, want 20s", got)
	}
}

// Re-stating the same non-zero level must not restart the clock — an Operator
// that re-sends set_intensity every turn would otherwise hide a long run.
func TestRepeatedLevelDoesNotRestartTheRun(t *testing.T) {
	d := &Duty{}
	d.Level(at(0), 0.5)
	d.Level(at(30), 0.5)
	d.Level(at(60), 0.6)
	if got := d.Continuous(at(90)); got != 90*time.Second {
		t.Errorf("Continuous = %v, want 90s — changing level is not a rest", got)
	}
}

func TestPeakRecordsTheHighestLevelRun(t *testing.T) {
	d := &Duty{}
	d.Level(at(0), 0.3)
	d.Pulse(at(10), 0.8, time.Second)
	d.Level(at(20), 0.2)
	if got := d.Peak(); got != 0.8 {
		t.Errorf("Peak = %v, want 0.8", got)
	}
}

// TestDutyIsFedByRealActions pins the wiring: the tracker must be driven by
// the execution path, not only by its own unit tests.
func TestDutyIsFedByRealActions(t *testing.T) {
	rec := &recExec{}
	s := NewSession("d1", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0

	s.execCapped(Action{Type: ActionSetIntensity, Params: map[string]any{"level": 0.5}})
	s.execCapped(Action{Type: ActionPulse, Params: map[string]any{"intensity": 0.4, "duration_ms": 2000.0}})

	if got := s.duty.Total(time.Now()); got < 2*time.Second {
		t.Errorf("duty total = %v, want at least the 2s pulse — actions are not feeding the tracker", got)
	}
	if s.duty.Peak() != 0.5 {
		t.Errorf("duty peak = %v, want 0.5", s.duty.Peak())
	}

	// Ending the session must close the run, not leave it open forever.
	s.execCapped(Action{Type: ActionEndSession})
	if c := s.duty.Continuous(time.Now()); c != 0 {
		t.Errorf("continuous run = %v after end_session, want 0", c)
	}
}

// Progress must carry the numbers, or nothing can see them.
func TestProgressReportsDuty(t *testing.T) {
	rec := &recExec{}
	s := NewSession("d2", "goal", nil, rec, "")
	// The ramp limiter is a separate mechanism from the one under test here;
	// leaving it on would clamp every first command to one step and mask
	// what this test measures. See TestIntensityCannotJumpStraightToFull.
	s.rampStep = 0
	s.execCapped(Action{Type: ActionPulse, Params: map[string]any{"intensity": 0.4, "duration_ms": 3000.0}})
	p := s.Progress()
	if p.DutyTotalSec < 3 {
		t.Errorf("Progress.DutyTotalSec = %d, want >= 3", p.DutyTotalSec)
	}
	if p.DutyPeak != 0.4 {
		t.Errorf("Progress.DutyPeak = %v, want 0.4", p.DutyPeak)
	}
}

// Back-to-back pulses ARE continuous draw. Counting them only toward the
// total made the headline figure read 0:00 for a whole pulse-driven session,
// which is exactly the case the number exists for.
func TestBackToBackPulsesChainIntoAContinuousRun(t *testing.T) {
	d := &Duty{}
	d.Pulse(at(0), 0.4, 15*time.Second)  // draws 0..15
	d.Pulse(at(15), 0.4, 15*time.Second) // draws 15..30, no gap
	if got := d.Continuous(at(30)); got != 30*time.Second {
		t.Errorf("Continuous = %v, want 30s — contiguous pulses are one run", got)
	}
}

// A real rest between pulses breaks the run.
func TestAGapBetweenPulsesBreaksTheRun(t *testing.T) {
	d := &Duty{}
	d.Pulse(at(0), 0.4, 10*time.Second) // draws 0..10
	d.Pulse(at(60), 0.4, 5*time.Second) // draws 60..65, after a 50s rest
	if got := d.Continuous(at(65)); got != 5*time.Second {
		t.Errorf("Continuous = %v, want 5s — the rest broke the run", got)
	}
	if got := d.Total(at(65)); got != 15*time.Second {
		t.Errorf("Total = %v, want 15s", got)
	}
}

// A pulse that has finished, with nothing after it, is not an open run.
func TestAFinishedPulseIsNotAnOpenRun(t *testing.T) {
	d := &Duty{}
	d.Pulse(at(0), 0.4, 5*time.Second)
	if got := d.Continuous(at(300)); got != 0 {
		t.Errorf("Continuous long after the pulse = %v, want 0", got)
	}
}
