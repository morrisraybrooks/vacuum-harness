package limits_test

import (
	"testing"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/safety"
	"github.com/morris/vacuum-agents/safety/limits"
)

// THE AGENT-FACING CEILING AND THE ENFORCED CEILING ARE THE SAME NUMBER.
//
// harness.MaxZonePressureMmHg restates limits.MaxPressureStimulationMmHg so
// the harness package does not depend on safety. A restated constant is a
// constant that drifts — this is the same failure as the hand-written "180"
// in two agent prompts that went stale the hour maxContinuousSec became 300,
// leaving the agents reasoning against a number the machine had stopped
// using.
//
// If these two separate, agents would be told one ceiling while the
// regulators enforced another.
func TestTheAgentCeilingMatchesTheEnforcedCeiling(t *testing.T) {
	if harness.MaxZonePressureMmHg != limits.MaxPressureStimulationMmHg {
		t.Errorf("harness.MaxZonePressureMmHg = %.1f but limits.MaxPressureStimulationMmHg = %.1f; "+
			"agents would be told a different ceiling than the one enforced",
			harness.MaxZonePressureMmHg, limits.MaxPressureStimulationMmHg)
	}
}

// THE AGENT-FACING PULSE RANGE AND THE ENFORCED ONE ARE THE SAME NUMBERS.
//
// harness.MinPulseHzForModes and MaxPulseHzForModes restate safety.MinPulseHz
// and safety.MaxPulseHz for the same reason as the ceiling: harness must not
// depend on safety. Same restatement, same drift risk, same guard.
//
// If these separate, the mode presets would describe a pulse the generator
// then clamps to something else — the mode would not be the mode anybody
// designed, and nothing would say so.
func TestTheModePulseRangeMatchesTheEnforcedRange(t *testing.T) {
	if harness.MinPulseHzForModes != safety.MinPulseHz {
		t.Errorf("harness.MinPulseHzForModes = %.1f but safety.MinPulseHz = %.1f",
			harness.MinPulseHzForModes, safety.MinPulseHz)
	}
	if harness.MaxPulseHzForModes != safety.MaxPulseHz {
		t.Errorf("harness.MaxPulseHzForModes = %.1f but safety.MaxPulseHz = %.1f",
			harness.MaxPulseHzForModes, safety.MaxPulseHz)
	}
}
