package config

import (
	"fmt"

	"github.com/morris/vacuum-agents/safety/limits"
)

// ClampToFloor forces every safety ceiling down to the floor in
// safety/limits and returns one Clamp per value it had to move.
//
// The ceiling for max pressure is MaxPressureStimulationMmHg (75), not
// EmergencyStopPressureMmHg (80). A software limit of 79 against a hardware
// trip of 80 leaves one mmHg of margin, which is no software safety layer at
// all: the point of two layers is that the gentler one acts first.
//
// Lowering is never clamped. Raising is always clamped. The caller decides
// what to do with the record; Load logs it and the API reports it.
func (c *Config) ClampToFloor() []Clamp {
	var clamps []Clamp

	ceiling := func(field string, value *float64, max float64, limitName string) {
		if *value > max {
			clamps = append(clamps, Clamp{
				Field:     field,
				Requested: *value,
				Applied:   max,
				Limit:     limitName,
			})
			*value = max
		}
	}

	p := &c.Safety.PressureLimits
	ceiling("safety.pressure_limits.max_pressure_mmhg",
		&p.MaxPressureMmHg,
		limits.MaxPressureStimulationMmHg,
		"limits.MaxPressureStimulationMmHg")
	ceiling("safety.pressure_limits.warning_threshold_mmhg",
		&p.WarningThresholdMmHg,
		limits.WarningThresholdMmHg,
		"limits.WarningThresholdMmHg")
	ceiling("safety.pressure_limits.anti_detachment_threshold_mmhg",
		&p.AntiDetachmentThresholdMmHg,
		limits.DefaultDetachmentThresholdMmHg,
		"limits.DefaultDetachmentThresholdMmHg")

	return clamps
}

// Validate reports configurations that parse but cannot be meant.
//
// It never mutates. An inverted pair is reported so the operator can fix it,
// not silently reordered into something they did not write.
func (c Config) Validate() []error {
	var errs []error

	p := c.Safety.PressureLimits
	if p.MinPressureMmHg > p.MaxPressureMmHg {
		errs = append(errs, fmt.Errorf(
			"safety.pressure_limits: min_pressure_mmhg (%.1f) is above max_pressure_mmhg (%.1f)",
			p.MinPressureMmHg, p.MaxPressureMmHg))
	}
	if p.WarningThresholdMmHg > p.MaxPressureMmHg {
		errs = append(errs, fmt.Errorf(
			"safety.pressure_limits: warning_threshold_mmhg (%.1f) is above max_pressure_mmhg (%.1f), so no warning can ever fire before the limit",
			p.WarningThresholdMmHg, p.MaxPressureMmHg))
	}

	a := c.Arousal.Thresholds
	if a.PlateauLevel > a.EdgeLevel {
		errs = append(errs, fmt.Errorf(
			"arousal.thresholds: plateau_level (%.2f) is above edge_level (%.2f)",
			a.PlateauLevel, a.EdgeLevel))
	}
	if a.EdgeLevel > a.CriticalLevel {
		errs = append(errs, fmt.Errorf(
			"arousal.thresholds: edge_level (%.2f) is above critical_level (%.2f)",
			a.EdgeLevel, a.CriticalLevel))
	}

	if t := c.Hardware.Thermal.MaxInternalTemperatureC; t <= 0 {
		errs = append(errs, fmt.Errorf(
			"hardware.thermal: max_internal_temperature_c (%.1f) must be above zero", t))
	}

	return errs
}
