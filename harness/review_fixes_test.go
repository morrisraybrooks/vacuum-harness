package harness

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// Finding 1 (Critical): the supervisor decided correctly and never acted.
// Backing off and stopping only reached the hardware when the Operator
// happened to emit another action, so between turns a pump could keep
// drawing at 70+ mmHg with the screen saying STOPPING.
func TestSupervisorVentsWithNoActionEmitted(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(0, 20)
	s := NewSupervisor(r, DefaultThresholds(), 20)

	var backoffs, stops int64
	var gotReason atomic.Value
	s.SetActions(
		func() error { atomic.AddInt64(&backoffs, 1); return nil },
		func(reason string) error {
			atomic.AddInt64(&stops, 1)
			gotReason.Store(reason)
			return nil
		},
	)

	base := time.Now()
	s.Observe(good(base, 0, 20))
	if atomic.LoadInt64(&backoffs) != 0 || atomic.LoadInt64(&stops) != 0 {
		t.Fatal("acted while watching")
	}

	// Crossing the warning threshold must cut the pump with no action in
	// flight and no model call.
	s.Observe(good(base, 2000, 62))
	if got := atomic.LoadInt64(&backoffs); got != 1 {
		t.Fatalf("back-off actions = %d, want 1: nothing cut the pump", got)
	}

	// Crossing the stop threshold must vent, likewise unprompted.
	s.Observe(good(base, 4000, 72))
	if got := atomic.LoadInt64(&stops); got != 1 {
		t.Fatalf("stop actions = %d, want 1: nothing vented", got)
	}
	if rs, _ := gotReason.Load().(string); !strings.Contains(rs, "72") {
		t.Errorf("stop reason = %q, want the reading in it", rs)
	}
}

// Staying on a rung must not re-fire: the hook is per transition.
func TestSupervisorActsOncePerTransition(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	var backoffs int64
	s.SetActions(func() error { atomic.AddInt64(&backoffs, 1); return nil }, nil)

	base := time.Now()
	for i := 0; i < 5; i++ {
		s.Observe(good(base, i*100, 62))
	}
	if got := atomic.LoadInt64(&backoffs); got != 1 {
		t.Fatalf("back-off actions = %d across five samples on one rung, want 1", got)
	}
}

// Finding 2 (Critical): a railed channel is not missing data. It is the
// highest pressure the front end can express, at or above where it rails.
// Dropping it and taking the max of its healthy neighbours reads an
// off-the-scale sensor as permission to continue — the spec's anti-goal with
// an extra step. Channel 0 is the outer seal, the one on the body.
func TestARailedChannelStopsEvenWhenItsNeighboursLookFine(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, adc.RailRaw) // outer seal, off the top of the scale
	r.SetPressure(1, 10)
	r.SetPressure(2, 10)

	sm := TakeSample(r, PressureChannels(), time.Now())
	if !sm.Railed {
		t.Fatalf("Sample.Railed = false with channel 0 at the rail: %+v", sm)
	}

	s := NewSupervisor(r, DefaultThresholds(), 20)
	if got := s.Observe(sm); got != RungStopping {
		t.Fatalf("rung = %v with a railed outer seal, want stopping", got)
	}
	if rs := s.Reason(); !strings.Contains(strings.ToLower(rs), "rail") {
		t.Errorf("Reason = %q, want it to name the railed channel", rs)
	}
}

// A read error on one channel is still tolerable: that is missing data, not
// an off-scale reading, and two sensors are still supervision.
func TestAReadErrorOnOneChannelIsStillTolerated(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetError(0, errTest)
	r.SetPressure(1, 10)
	r.SetPressure(2, 10)

	sm := TakeSample(r, PressureChannels(), time.Now())
	if sm.Railed {
		t.Error("Railed = true for a read error; that is missing data, not an off-scale reading")
	}
	if sm.Fault != nil {
		t.Errorf("Fault = %v with two channels reading, want nil", sm.Fault)
	}
}

// Finding 3 (Important): the hold counter advanced on any sample while the
// rung was held, so pressure sitting in the hysteresis band — below the
// warning threshold, i.e. the back-off working — still ended the session,
// with a reason string that stated something untrue about the reading.
func TestHoldsOnlyCountWhilePressureIsStillAtOrAboveWarn(t *testing.T) {
	holdPeriod, holdsBeforeStop = 10*time.Millisecond, 3
	defer func() { holdPeriod, holdsBeforeStop = 2*time.Second, 3 }()

	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	s.Observe(good(base, 0, 61)) // enter the rung
	for i := 1; i <= 10; i++ {
		// In the band: below warn, above warn-hysteresis. The back-off is
		// working; this must not be counted as a failed hold.
		if got := s.Observe(good(base, i*20, 57)); got == RungStopping {
			t.Fatalf("stopped at 57 mmHg, below the 60 warn: the back-off was working")
		}
	}
}

// Finding 4 (Important): Tighten ratcheted warn and stop but replaced the
// climb limit and the hysteresis wholesale, so a save could raise the climb
// limit and disable the fast-climb rung entirely.
func TestTightenRefusesARaisedClimbLimit(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	loose := DefaultThresholds()
	loose.ClimbMmHgPerSec = 10000

	if err := s.Tighten(loose); err == nil {
		t.Fatal("Tighten accepted a climb limit of 10000 mmHg/s; the fast-climb rung is now unreachable")
	}
	if got := s.Thresholds().ClimbMmHgPerSec; got != DefaultThresholds().ClimbMmHgPerSec {
		t.Errorf("climb = %v after a refused tighten, want it kept", got)
	}
}

func TestTightenRefusesAShrunkHysteresis(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	loose := DefaultThresholds()
	loose.HysteresisMmHg = 0.5 // recovery becomes almost immediate

	if err := s.Tighten(loose); err == nil {
		t.Fatal("Tighten accepted a shrunk hysteresis band")
	}
}

// A pressure stop must end every live session, not just the one that happens
// to emit the next action.
func TestStopAllEndsEveryLiveSession(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	a := m.CreateGame("one", "")
	b := m.CreateGame("two", "")

	m.StopAll("pressure 72.0 mmHg, at or above the 70.0 mmHg stop threshold")

	for i, s := range []*Session{a, b} {
		if !s.Done() {
			t.Errorf("session %d not done after StopAll", i)
		}
		w := s.LastWatch()
		if w.Safeword {
			t.Errorf("session %d reported as a safeword", i)
		}
		if !strings.Contains(w.Reason, "72") {
			t.Errorf("session %d reason = %q, want the reading", i, w.Reason)
		}
	}
}
