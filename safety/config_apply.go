package safety

import (
	"fmt"

	"github.com/morris/vacuum-agents/config"
	"github.com/morris/vacuum-agents/hardware/adc"
)

// SetSessionActive tells the guardian whether a session is running. While one
// is, a safety ceiling may move down but never up.
func (a *SafetyGuardianAgent) SetSessionActive(active bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sessionActive = active
}

// IsSessionActive reports whether a session is running.
func (a *SafetyGuardianAgent) IsSessionActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionActive
}

// PendingCheckIntervalMs returns the check interval the config asked for,
// which takes effect at the next restart. The settings page labels this field
// restart-only; this is the value it will get.
func (a *SafetyGuardianAgent) PendingCheckIntervalMs() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.pendingCheckIntervalMs
}

// ApplyConfig takes the guardian's enforced limits from the config file.
//
// While a session is running, a ceiling may only move down: raising one is
// the single change that can injure someone. A config containing any illegal
// raise is refused whole, so a caller cannot half-apply it and leave the
// guardian in a state nobody chose.
//
// The config passed here is expected to have been through ClampToFloor
// already; this method does not clamp, it only enforces the during-session
// direction rule.
func (a *SafetyGuardianAgent) ApplyConfig(c config.Config) error {
	p := c.Safety.PressureLimits

	// The effective ceiling can never exceed what the sensor can read: above
	// the rail the reading stops rising and no limit above it can fire.
	if sensor := config.SensorCeilingMmHg(adc.DefaultCalibration()); sensor > 0 {
		if p.MaxPressureMmHg > sensor {
			p.MaxPressureMmHg = sensor
		}
		if p.MaxVacuumMmHg > sensor {
			p.MaxVacuumMmHg = sensor
		}
		if p.WarningThresholdMmHg > sensor {
			p.WarningThresholdMmHg = sensor
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.sessionActive {
		type ceiling struct {
			field    string
			current  float64
			proposed float64
		}
		for _, cg := range []ceiling{
			{"max_pressure_mmhg", a.config.MaxPressureMmHg, p.MaxPressureMmHg},
			{"warning_threshold_mmhg", a.config.WarningPressureMmHg, p.WarningThresholdMmHg},
			{"max_vacuum_mmhg", a.config.MaxVacuumMmHg, p.MaxVacuumMmHg},
		} {
			if cg.proposed > cg.current {
				return fmt.Errorf(
					"refusing to raise %s from %.1f to %.1f while a session is running; lower it or end the session first",
					cg.field, cg.current, cg.proposed)
			}
		}
	}

	a.config.MaxPressureMmHg = p.MaxPressureMmHg
	a.config.MinPressureMmHg = p.MinPressureMmHg
	a.config.MaxVacuumMmHg = p.MaxVacuumMmHg
	a.config.WarningPressureMmHg = p.WarningThresholdMmHg
	a.config.StopOnCritical = c.Safety.SafetyFeatures.StopOnCritical

	// CheckIntervalMs is restart-only. monitor() reads a.config.CheckIntervalMs
	// without the lock and builds its ticker once, so writing the live value
	// here would be a data race that has no effect anyway. Hold it for the
	// next boot instead of pretending it applied.
	a.pendingCheckIntervalMs = c.Safety.SafetyFeatures.CheckIntervalMs

	// Rebuild the exposed limit table, or the settings page would keep
	// rendering the values from boot.
	a.initializeLimits()
	return nil
}
