package config

import (
	"fmt"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// ClampToSensorRange forces the safety ceilings down to what the pressure
// sensor can actually measure, and records each one.
//
// This is not a tissue limit. It exists because a ceiling above the sensor's
// range is not a ceiling at all: the channel rails, the reading stops rising,
// and the guardian sits there believing it is protecting the operator at a
// pressure it physically cannot see.
//
// With the shipped MCP3008 front end -- 3.3 V reference, 10-bit, a 20/30
// divider and 16.67 mmHg/V -- the ceiling is about 78.8 mmHg. The published
// clinical working range for these devices starts at 100 mmHg, so the stock
// hardware cannot reach a therapeutic pressure and cannot measure one either.
// That is a hardware limitation, reported here rather than hidden by picking
// software numbers that happen to fit the instrument.
func (c *Config) ClampToSensorRange(cal adc.Calibration) []Clamp {
	max := adc.MaxRepresentablePressure(adc.OuterSealChannel, cal)
	if max <= 0 {
		return nil
	}

	var clamps []Clamp
	ceiling := func(field string, value *float64) {
		if *value > max {
			clamps = append(clamps, Clamp{
				Field:     field,
				Requested: *value,
				Applied:   max,
				Limit: fmt.Sprintf(
					"sensor range: the pressure channel rails at %.1f mmHg with this calibration", max),
			})
			*value = max
		}
	}

	p := &c.Safety.PressureLimits
	ceiling("safety.pressure_limits.max_pressure_mmhg", &p.MaxPressureMmHg)
	ceiling("safety.pressure_limits.max_vacuum_mmhg", &p.MaxVacuumMmHg)
	ceiling("safety.pressure_limits.warning_threshold_mmhg", &p.WarningThresholdMmHg)

	return clamps
}

// SensorCapability describes what the pressure front end can actually measure
// against what the config asks for. It is reported separately from Clamp
// because "we refused your setting for safety" and "your hardware cannot reach
// your setting" are different messages and the first must not be buried in the
// second.
type SensorCapability struct {
	ConfiguredCeilingMmHg float64 `json:"configuredCeilingMmHg"`
	SensorCeilingMmHg     float64 `json:"sensorCeilingMmHg"`
	// Shortfall is true when the sensor cannot read as high as the config
	// asks. The guardian's effective ceiling is then the sensor's, not the
	// configured one, and no software limit above it can do anything.
	Shortfall bool   `json:"shortfall"`
	Note      string `json:"note,omitempty"`
}

// Capability compares the configured ceiling with the sensor's range.
func (c Config) Capability(cal adc.Calibration) SensorCapability {
	sensor := adc.MaxRepresentablePressure(adc.OuterSealChannel, cal)
	configured := c.Safety.PressureLimits.MaxPressureMmHg
	cap := SensorCapability{
		ConfiguredCeilingMmHg: configured,
		SensorCeilingMmHg:     sensor,
		Shortfall:             sensor < configured,
	}
	if cap.Shortfall {
		cap.Note = fmt.Sprintf(
			"the pressure channel rails at %.1f mmHg, below the configured ceiling of %.1f; "+
				"the effective ceiling is the sensor's and the published clinical range starts at 100 mmHg",
			sensor, configured)
	}
	return cap
}

// SensorCeilingMmHg reports the highest pressure the front end can represent,
// for the settings page to show beside the configured ceiling.
func SensorCeilingMmHg(cal adc.Calibration) float64 {
	return adc.MaxRepresentablePressure(adc.OuterSealChannel, cal)
}
