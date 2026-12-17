package estop_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety/limits"
)

// --- C3: Reset must not hold the latch across blocking hardware I/O ---

// TestTriggerNotBlockedByAReseInProgress: a person sends reset, the SPI bus
// stalls inside the condition check, and then they press the emergency button.
// The button must still work.
func TestTriggerNotBlockedByAResetInProgress(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)
	if err := l.Trigger(estop.ReasonButton, "first"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}

	release := make(chan struct{})
	checkEntered := make(chan struct{})
	go func() {
		_ = l.Reset(func() error {
			close(checkEntered)
			<-release // simulates a wedged SPI ioctl
			return nil
		})
	}()
	<-checkEntered

	done := make(chan struct{})
	go func() {
		_ = l.Trigger(estop.ReasonOverPressure, "button pressed mid-reset")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		close(release)
		t.Fatal("Trigger blocked behind a reset's hardware read: the emergency button is silenced")
	}
	close(release)
}

// TestResetRefusedWhenRetriggeredDuringCheck: if a trip arrives while the
// reset's check is running, the reset must not clear the new latch.
func TestResetRefusedWhenRetriggeredDuringCheck(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)
	if err := l.Trigger(estop.ReasonButton, "first"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}

	release := make(chan struct{})
	entered := make(chan struct{})
	resErr := make(chan error, 1)
	go func() {
		resErr <- l.Reset(func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	// A fresh trip arrives mid-check.
	_ = l.Trigger(estop.ReasonOverPressure, "tripped during reset")
	close(release)

	if err := <-resErr; err == nil {
		t.Error("Reset succeeded despite a trip arriving during the check")
	}
	if !l.Latched() {
		t.Error("latch cleared despite a trip arriving during the check")
	}
}

// --- C4: a failed vent must not be a quiet terminal state ---

type flakySafer struct {
	mu       sync.Mutex
	calls    int
	failFor  int
	lastErr  error
	attempts int
}

func (f *flakySafer) EnterFullVentState() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.attempts++
	if f.calls <= f.failFor {
		f.lastErr = errors.New("solenoid write failed")
		return f.lastErr
	}
	return nil
}

func (f *flakySafer) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestFailedVentIsRetriedOnNextTrigger(t *testing.T) {
	f := &flakySafer{failFor: 1}
	l := estop.NewLatch(f)

	if err := l.Trigger(estop.ReasonButton, "first"); err == nil {
		t.Fatal("Trigger = nil error, want the vent failure")
	}
	if !l.VentFailed() {
		t.Fatal("VentFailed() = false after a failed vent")
	}

	// A second trigger must re-attempt, because the machine is not safe yet.
	if err := l.Trigger(estop.ReasonButton, "second"); err != nil {
		t.Errorf("second Trigger = %v, want nil once the vent succeeds", err)
	}
	if f.Calls() < 2 {
		t.Errorf("EnterFullVentState called %d times, want at least 2: a failed vent was never retried", f.Calls())
	}
	if l.VentFailed() {
		t.Error("VentFailed() still true after a successful retry")
	}
}

func TestSuccessfulVentIsStillIdempotent(t *testing.T) {
	f := &flakySafer{failFor: 0}
	l := estop.NewLatch(f)
	_ = l.Trigger(estop.ReasonButton, "a")
	_ = l.Trigger(estop.ReasonButton, "b")
	if f.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times, want 1 when the vent succeeded", f.Calls())
	}
}

func TestResetRefusedWhileVentFailed(t *testing.T) {
	f := &flakySafer{failFor: 99}
	l := estop.NewLatch(f)
	_ = l.Trigger(estop.ReasonButton, "x")

	if err := l.Reset(func() error { return nil }); err == nil {
		t.Error("Reset succeeded while the machine was never confirmed vented")
	}
}

// --- I2: the bottom rail and sensor staleness ---

func TestStuckAtZeroTripsAsSensorFault(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(adc.OuterSealChannel, 0) // disconnected sensor reads 0 counts
	s := &stubSafer{}
	l := estop.NewLatch(s)
	m := estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz)
	runMonitor(t, m)

	waitFor(t, "a bottom-railed sensor to trip the latch", l.Latched)
	reason, _, _ := l.Reason()
	if reason != estop.ReasonSensorFault {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonSensorFault)
	}
}

func TestStaleReadingsTripAsSensorFault(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(adc.OuterSealChannel, 20)
	s := &stubSafer{}
	l := estop.NewLatch(s)
	m := estop.NewPressureMonitorWithTimeout(r, adc.OuterSealChannel, l, fastHz, 30*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.Run(ctx)

	// Let a good reading land, then make every read hang-equivalent: errors
	// stop updating lastAt, and the staleness watchdog must notice.
	waitFor(t, "a first good reading", func() bool { _, at := m.Last(); return !at.IsZero() })
	r.SetError(adc.OuterSealChannel, errors.New("bus stalled"))

	waitFor(t, "stale readings to trip the latch", l.Latched)
}

// --- I1: every pressure chamber must be watched ---

func TestAllPressureChannelsAreMonitored(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetCalibration(adc.Calibration{Slope: 60.0, Offset: 0})
	for _, ch := range []int{0, 1, 2} {
		r.SetPressure(ch, 10)
	}
	s := &stubSafer{}
	l := estop.NewLatch(s)

	mons := estop.NewPressureMonitors(r, []int{0, 1, 2}, l, fastHz)
	if len(mons) != 3 {
		t.Fatalf("NewPressureMonitors returned %d monitors, want 3", len(mons))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, m := range mons {
		go m.Run(ctx)
	}

	// Over-pressure in the clitoral cylinder (channel 2) must trip.
	r.SetPressure(2, limits.EmergencyStopPressureMmHg+10)
	waitFor(t, "channel 2 over-pressure to trip the latch", l.Latched)
}
