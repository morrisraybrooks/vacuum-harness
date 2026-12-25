package fluid

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

// Same defect as the arousal analyst: SetSensorCallbacks is called only from
// tests, so in production the FluidAnalyst runs blind and reports no fluid
// forever. See TestAnArousalAnalystWithNoSensorsSaysSo.
func TestAFluidAnalystWithNoSensorsSaysSo(t *testing.T) {
	a := NewFluidAnalyst()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	if a.SensorsWired() {
		t.Error("an analyst with no callbacks claims to have sensors")
	}

	a.SetSensorCallbacks(func(string) (float64, error) { return 1, nil }, nil, nil, nil)

	if !a.SensorsWired() {
		t.Error("an analyst with a weight sensor says it has none")
	}
}
