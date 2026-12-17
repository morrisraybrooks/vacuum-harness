package adc_test

import (
	"math"
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

const eps = 1e-9

func TestSensorVoltsUndoesDividerOnPressureChannels(t *testing.T) {
	// Channels 0-2 sit behind a 20k/30k divider; the conversion undoes it.
	want := (512.0 * 3.3 / 1024.0) / (20.0 / 30.0)
	got := adc.SensorVolts(0, 512)
	if math.Abs(got-want) > eps {
		t.Errorf("SensorVolts(0, 512) = %v, want %v", got, want)
	}
}

func TestSensorVoltsLeavesNonPressureChannelsAlone(t *testing.T) {
	want := 512.0 * 3.3 / 1024.0
	got := adc.SensorVolts(3, 512)
	if math.Abs(got-want) > eps {
		t.Errorf("SensorVolts(3, 512) = %v, want %v", got, want)
	}
}

func TestIsPressureChannel(t *testing.T) {
	for _, ch := range []int{0, 1, 2} {
		if !adc.IsPressureChannel(ch) {
			t.Errorf("IsPressureChannel(%d) = false, want true", ch)
		}
	}
	for _, ch := range []int{-1, 3, 7, 8} {
		if adc.IsPressureChannel(ch) {
			t.Errorf("IsPressureChannel(%d) = true, want false", ch)
		}
	}
}

// TestPressureFromRawRailPinnedReturnsMinusOne covers Review Focus 2: a sensor
// pinned at the top rail is not a low pressure reading. Returning -1.0 is how
// the C++ flags it, and every caller must treat it as a fault rather than
// comparing it against a limit.
func TestPressureFromRawRailPinnedReturnsMinusOne(t *testing.T) {
	for _, raw := range []uint16{1020, 1021, 1023} {
		got := adc.PressureFromRaw(0, raw, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
		if got != -1.0 {
			t.Errorf("PressureFromRaw(0, %d) = %v, want -1.0", raw, got)
		}
	}
	// One below the rail threshold is a normal reading.
	if got := adc.PressureFromRaw(0, 1019, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg); got == -1.0 {
		t.Error("PressureFromRaw(0, 1019) = -1.0, want a real reading")
	}
}

func TestPressureFromRawClampsAtZero(t *testing.T) {
	// raw 0 gives 0 V, so slope*0 + (-3.33) is negative and must clamp.
	got := adc.PressureFromRaw(0, 0, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
	if got != 0.0 {
		t.Errorf("PressureFromRaw(0, 0) = %v, want 0.0", got)
	}
}

func TestPressureFromRawNonPressureChannelIgnoresRail(t *testing.T) {
	got := adc.PressureFromRaw(3, 1023, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
	if got == -1.0 {
		t.Error("PressureFromRaw(3, 1023) = -1.0, want a real reading on a non-pressure channel")
	}
}

func TestPressureFromRawAppliesSlopeAndOffset(t *testing.T) {
	const raw = 512
	volts := adc.SensorVolts(0, raw)
	want := volts*adc.DefaultSlopeMmHgPerVolt + adc.DefaultOffsetMmHg
	got := adc.PressureFromRaw(0, raw, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
	if math.Abs(got-want) > eps {
		t.Errorf("PressureFromRaw(0, %d) = %v, want %v", raw, got, want)
	}
}

func TestConstantsMatchCppSource(t *testing.T) {
	if adc.ReferenceVoltage != 3.3 {
		t.Errorf("ReferenceVoltage = %v, want 3.3", adc.ReferenceVoltage)
	}
	if adc.Resolution != 1024 {
		t.Errorf("Resolution = %v, want 1024", adc.Resolution)
	}
	if adc.PressureDividerRatio != 20.0/30.0 {
		t.Errorf("PressureDividerRatio = %v, want 20/30", adc.PressureDividerRatio)
	}
	if adc.RailRaw != 1020 {
		t.Errorf("RailRaw = %v, want 1020", adc.RailRaw)
	}
	if adc.DefaultSlopeMmHgPerVolt != 16.67 {
		t.Errorf("DefaultSlopeMmHgPerVolt = %v, want 16.67", adc.DefaultSlopeMmHgPerVolt)
	}
	if adc.DefaultOffsetMmHg != -3.33 {
		t.Errorf("DefaultOffsetMmHg = %v, want -3.33", adc.DefaultOffsetMmHg)
	}
}
