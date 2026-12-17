package estop_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety/limits"
)

const fastHz = 1000

func newPressure(t *testing.T) (*adc.FakeReader, *stubSafer, *estop.Latch) {
	t.Helper()
	r := adc.NewFakeReader()
	s := &stubSafer{}
	return r, s, estop.NewLatch(s)
}

func runMonitor(t *testing.T, m *estop.PressureMonitor) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go m.Run(ctx)
}

// TestTheTripIsReachableBySensor is the deliberate update the previous version
// of this test asked for.
//
// It used to record that the 80 mmHg trip sat ABOVE the ~78.8 mmHg rail, so the
// over-pressure comparison could never evaluate true. The machine still failed
// safe then — a pinned sensor trips as a fault and vents — but it vented at
// sensor saturation rather than at a chosen pressure, and the threshold was
// decorative.
//
// The trip is now 78.0 mmHg, just inside the rail, so the comparison fires at a
// defined pressure. The rail-pinned fault path remains underneath it as a
// backstop; see TestRailPinnedReadingTripsAsFault.
func TestTheTripIsReachableBySensor(t *testing.T) {
	maxP := adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration())
	if maxP < limits.EmergencyStopPressureMmHg {
		t.Fatalf("max representable pressure %.2f mmHg is below the %.1f mmHg trip; "+
			"the over-pressure comparison can never fire and the machine would only vent on sensor saturation",
			maxP, limits.EmergencyStopPressureMmHg)
	}
	t.Logf("trip %.1f mmHg is inside the %.2f mmHg rail: over-pressure fires at a chosen pressure",
		limits.EmergencyStopPressureMmHg, maxP)
}

func TestPressureAboveLimitTriggers(t *testing.T) {
	r, _, l := newPressure(t)
	// A calibration under which 80 mmHg is representable, so the over-pressure
	// path itself is exercised rather than the rail-pinned path.
	r.SetCalibration(adc.Calibration{Slope: 60.0, Offset: 0})
	r.SetPressure(adc.OuterSealChannel, limits.EmergencyStopPressureMmHg+10)
	runMonitor(t, estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz))

	waitFor(t, "over-pressure to trip the latch", l.Latched)
	reason, _, _ := l.Reason()
	if reason != estop.ReasonOverPressure {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonOverPressure)
	}
}

// TestPressureAtLimitTriggers: the constant is a limit, not a target.
func TestPressureAtLimitTriggers(t *testing.T) {
	r, _, l := newPressure(t)
	// Find the smallest raw count whose converted pressure is >= the limit,
	// so the test sits exactly on the boundary rather than near it.
	cal := adc.Calibration{Slope: 60.0, Offset: 0}
	r.SetCalibration(cal)
	var raw uint16
	found := false
	for raw = 0; raw < adc.RailRaw; raw++ {
		p := adc.PressureFromRaw(adc.OuterSealChannel, raw, cal.Slope, cal.Offset)
		if p >= limits.EmergencyStopPressureMmHg {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no raw count reaches the limit under the test calibration")
	}
	r.SetRaw(adc.OuterSealChannel, raw)
	runMonitor(t, estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz))

	waitFor(t, "a reading at the limit to trip the latch", l.Latched)
}

func TestPressureBelowLimitDoesNotTrigger(t *testing.T) {
	r, _, l := newPressure(t)
	// Comfortably inside the rail and well below the trip.
	r.SetPressure(adc.OuterSealChannel, limits.EmergencyStopPressureMmHg-20)
	m := estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz)
	runMonitor(t, m)

	time.Sleep(50 * time.Millisecond)
	if l.Latched() {
		p, _ := m.Last()
		t.Errorf("latch tripped below the limit; last reading %v", p)
	}
}

// TestRailPinnedReadingTriggers covers Review Focus 2, the finding most likely
// to pass a casual review: PressureFromRaw returns -1.0 for a rail-pinned
// sensor, and -1.0 < 80.0 reads as "safe" to a naive comparison.
func TestRailPinnedReadingTriggers(t *testing.T) {
	r, _, l := newPressure(t)
	r.SetRaw(adc.OuterSealChannel, 1023)
	runMonitor(t, estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz))

	waitFor(t, "a rail-pinned sensor to trip the latch", l.Latched)
	reason, _, _ := l.Reason()
	if reason != estop.ReasonSensorFault {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonSensorFault)
	}
}

func TestPressureAboveMaxValidTriggers(t *testing.T) {
	r, _, l := newPressure(t)
	r.SetPressure(adc.OuterSealChannel, limits.MaxValidPressure+50)
	runMonitor(t, estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz))

	waitFor(t, "an impossible reading to trip the latch", l.Latched)
}

// TestSustainedReadErrorsTriggerSensorFault covers Review Focus 1: a sensor
// that stops answering must never read as "pressure fine".
func TestSustainedReadErrorsTriggerSensorFault(t *testing.T) {
	r, _, l := newPressure(t)
	r.SetError(adc.OuterSealChannel, errors.New("spi timeout"))
	runMonitor(t, estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz))

	waitFor(t, "sustained read errors to trip the latch", l.Latched)
	reason, _, _ := l.Reason()
	if reason != estop.ReasonSensorFault {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonSensorFault)
	}
}

func TestSingleReadErrorDoesNotTrigger(t *testing.T) {
	r, _, l := newPressure(t)
	r.SetPressure(adc.OuterSealChannel, 10)
	m := estop.NewPressureMonitor(r, adc.OuterSealChannel, l, 50) // 20 ms period
	runMonitor(t, m)

	r.SetError(adc.OuterSealChannel, errors.New("one blip"))
	time.Sleep(25 * time.Millisecond)
	r.SetError(adc.OuterSealChannel, nil)
	time.Sleep(60 * time.Millisecond)

	if l.Latched() {
		t.Error("a single read error tripped the latch")
	}
}

func TestLastReportsMostRecentReading(t *testing.T) {
	r, _, l := newPressure(t)
	r.SetPressure(adc.OuterSealChannel, 42)
	m := estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz)
	runMonitor(t, m)

	waitFor(t, "a reading to arrive", func() bool {
		_, at := m.Last()
		return !at.IsZero()
	})
	p, _ := m.Last()
	if p < 35 || p > 50 {
		t.Errorf("Last() = %v, want roughly 42", p)
	}
}

func TestMonitorStopsOnContextCancel(t *testing.T) {
	r, _, l := newPressure(t)
	m := estop.NewPressureMonitor(r, adc.OuterSealChannel, l, fastHz)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- m.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want nil or context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancel")
	}
}
