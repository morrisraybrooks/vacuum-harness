package limits_test

import (
	"testing"

	"github.com/morris/vacuum-agents/harness"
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
