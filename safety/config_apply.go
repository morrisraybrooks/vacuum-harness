package safety

import (
	"fmt"

	"github.com/morris/vacuum-agents/config"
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
			{"max_vacuum_mmhg", a.config.MaxVacuumMmHg, p.MaxPressureMmHg},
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
	a.config.MaxVacuumMmHg = p.MaxPressureMmHg
	a.config.WarningPressureMmHg = p.WarningThresholdMmHg
	a.config.CheckIntervalMs = c.Safety.SafetyFeatures.CheckIntervalMs
	a.config.StopOnCritical = c.Safety.SafetyFeatures.StopOnCritical

	// Rebuild the exposed limit table, or the settings page would keep
	// rendering the values from boot.
	a.initializeLimits()
	return nil
}
