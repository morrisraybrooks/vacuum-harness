package config

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// A ceiling the sensor cannot measure is not a ceiling. The MCP3008 front end
// tops out around 78.8 mmHg, well below the published clinical range, so a
// config asking for a therapeutic pressure must be clamped to what the
// hardware can actually see -- loudly, not silently.
func TestACeilingAboveTheSensorRangeIsClamped(t *testing.T) {
	c := Default()
	// The shipped defaults sit below the rail by design, so ask for a
	// therapeutic pressure the sensor cannot see.
	c.Safety.PressureLimits.MaxPressureMmHg = 180
	c.Safety.PressureLimits.MaxVacuumMmHg = 180
	clamps := c.ClampToSensorRange(adc.DefaultCalibration())

	max := adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration())
	if got := c.Safety.PressureLimits.MaxPressureMmHg; got > max {
		t.Errorf("ceiling %.1f exceeds what the sensor can read (%.1f); the guardian would believe it was protecting at a pressure it cannot measure", got, max)
	}
	if len(clamps) == 0 {
		t.Error("the sensor limit was applied with no record; a silent clamp is the anti-goal")
	}
	for _, cl := range clamps {
		if cl.Limit == "" {
			t.Error("a sensor clamp did not name its limit")
		}
	}
}

// Once the hardware can reach the clinical range, the clamp must stop firing.
func TestABetterSensorLiftsTheClamp(t *testing.T) {
	// A front end with ~4x the span, enough to cover the therapeutic range.
	better := adc.Calibration{Slope: adc.DefaultSlopeMmHgPerVolt * 4, Offset: adc.DefaultOffsetMmHg}
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 180
	if clamps := c.ClampToSensorRange(better); len(clamps) != 0 {
		t.Errorf("a sensor that spans the range still clamped: %+v", clamps)
	}
	if c.Safety.PressureLimits.MaxPressureMmHg != 180 {
		t.Errorf("the ceiling was lowered to %v despite adequate sensor range", c.Safety.PressureLimits.MaxPressureMmHg)
	}
}
