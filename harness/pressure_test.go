package harness

import (
	"errors"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety/limits"
)

func TestRungForBoundaries(t *testing.T) {
	th := DefaultThresholds()
	for _, tc := range []struct {
		mmHg float64
		want Rung
	}{
		{59.9, RungWatching},
		{60.0, RungBackedOff}, // at or above: the boundary belongs to backing off
		{60.1, RungBackedOff},
		{69.9, RungBackedOff},
		{70.0, RungStopping},
		{70.1, RungStopping},
	} {
		if got := th.RungFor(tc.mmHg, RungWatching); got != tc.want {
			t.Errorf("RungFor(%.1f, watching) = %v, want %v", tc.mmHg, got, tc.want)
		}
	}
}

func TestRungForHysteresisHoldsUntilBelowFiftyFive(t *testing.T) {
	th := DefaultThresholds()
	for _, tc := range []struct {
		mmHg float64
		want Rung
	}{
		{59.0, RungBackedOff},
		{55.0, RungBackedOff}, // the band is exclusive: 55 is not yet clear
		{54.9, RungWatching},
	} {
		if got := th.RungFor(tc.mmHg, RungBackedOff); got != tc.want {
			t.Errorf("RungFor(%.1f, backed_off) = %v, want %v", tc.mmHg, got, tc.want)
		}
	}
}

func TestRungForNeverLeavesStopping(t *testing.T) {
	th := DefaultThresholds()
	if got := th.RungFor(0.0, RungStopping); got != RungStopping {
		t.Errorf("RungFor(0, stopping) = %v, want stopping: the rung is terminal", got)
	}
}

func TestValidateRefusesAStopAtTheDaemonsThreshold(t *testing.T) {
	th := Thresholds{WarnMmHg: 60, StopMmHg: limits.EmergencyStopPressureMmHg, HysteresisMmHg: 5, ClimbMmHgPerSec: 10}
	if err := th.Validate(); err == nil {
		t.Fatalf("Validate() = nil for a stop at %.1f; that threshold belongs to cmd/estop and the front end rails just above it", limits.EmergencyStopPressureMmHg)
	}
}

func TestValidateRefusesWarnAboveStop(t *testing.T) {
	th := Thresholds{WarnMmHg: 71, StopMmHg: 70, HysteresisMmHg: 5, ClimbMmHgPerSec: 10}
	if err := th.Validate(); err == nil {
		t.Fatal("Validate() = nil with warn above stop")
	}
}

func TestDefaultThresholdsAreValid(t *testing.T) {
	if err := DefaultThresholds().Validate(); err != nil {
		t.Fatalf("DefaultThresholds().Validate() = %v, want nil", err)
	}
}

func TestRungStrings(t *testing.T) {
	for r, want := range map[Rung]string{
		RungWatching:  "watching",
		RungBackedOff: "backed_off",
		RungStopping:  "stopping",
	} {
		if got := r.String(); got != want {
			t.Errorf("Rung(%d).String() = %q, want %q", int(r), got, want)
		}
	}
}

func TestTakeSampleTakesTheWorstChannel(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(0, 20)
	r.SetPressure(1, 65)
	r.SetPressure(2, 30)

	s := TakeSample(r, PressureChannels(), time.Now())
	if s.Fault != nil {
		t.Fatalf("Fault = %v, want nil", s.Fault)
	}
	if s.MmHg < 64.5 || s.MmHg > 65.5 {
		t.Errorf("MmHg = %.2f, want ~65: the worst channel governs", s.MmHg)
	}
	if s.Channel != 1 {
		t.Errorf("Channel = %d, want 1", s.Channel)
	}
}

// A railed pressure channel reads -1.0. Taken as a pressure that is "below
// every threshold", which is exactly backwards: the sensor has failed.
func TestTakeSampleTreatsARailPinnedReadingAsAFaultNotALowPressure(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, adc.RailRaw)
	r.SetPressure(1, 10)
	r.SetPressure(2, 10)

	if v, err := r.ReadPressure(0); err != nil || v >= 0 {
		t.Fatalf("precondition: ReadPressure(0) = %v, %v; want a negative rail reading", v, err)
	}

	s := TakeSample(r, PressureChannels(), time.Now())
	if s.Fault != nil {
		t.Fatalf("Fault = %v, want nil: two channels still read", s.Fault)
	}
	if s.MmHg < 0 {
		t.Fatalf("MmHg = %.2f: a railed channel was taken as a pressure", s.MmHg)
	}
	if s.MmHg < 9.5 || s.MmHg > 10.5 {
		t.Errorf("MmHg = %.2f, want ~10 from the readable channels", s.MmHg)
	}
	if s.Channel == 0 {
		t.Error("Channel = 0: the railed channel was chosen as the worst reading")
	}
}

// Railed and unreadable are different conditions and are reported
// differently: a railed channel is a reading off the top of the scale and
// stops the session at once, while unreadable channels are missing data and
// stop it only once no channel reads at all.
func TestTakeSampleReportsRailedSeparatelyFromUnreadable(t *testing.T) {
	r := adc.NewFakeReader()
	for _, ch := range PressureChannels() {
		r.SetRaw(ch, adc.RailRaw)
	}
	s := TakeSample(r, PressureChannels(), time.Now())
	if !s.Railed {
		t.Fatal("Railed = false with every channel railed")
	}
	if s.Fault != nil {
		t.Errorf("Fault = %v for railed channels; railed is a reading, not missing data", s.Fault)
	}

	// Two channels now read, but channel 0 is still at the rail: that is
	// still an off-scale reading and must not be masked.
	r.SetPressure(1, 12)
	r.SetPressure(2, 15)
	s = TakeSample(r, PressureChannels(), time.Now())
	if !s.Railed {
		t.Error("Railed = false with channel 0 still at the rail and its neighbours healthy")
	}
	if s.Fault != nil {
		t.Errorf("Fault = %v with two channels readable, want nil", s.Fault)
	}
}

func TestTakeSampleCountsAReadErrorAsAFaultedChannel(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetError(0, errors.New("spi transfer"))
	r.SetPressure(1, 22)
	r.SetPressure(2, 18)

	s := TakeSample(r, PressureChannels(), time.Now())
	if s.Fault != nil {
		t.Fatalf("Fault = %v, want nil: channels 1 and 2 read", s.Fault)
	}
	if s.MmHg < 21.5 || s.MmHg > 22.5 {
		t.Errorf("MmHg = %.2f, want ~22", s.MmHg)
	}

	for _, ch := range PressureChannels() {
		r.SetError(ch, errors.New("spi transfer"))
	}
	if s := TakeSample(r, PressureChannels(), time.Now()); s.Fault == nil {
		t.Fatal("Fault = nil with every channel erroring")
	}
}

func TestPressureChannelsAreTheDividerChannels(t *testing.T) {
	got := PressureChannels()
	if len(got) != 3 {
		t.Fatalf("PressureChannels() = %v, want three", got)
	}
	for _, ch := range got {
		if !adc.IsPressureChannel(ch) {
			t.Errorf("channel %d is not a pressure channel", ch)
		}
	}
}
