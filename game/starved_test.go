package game

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

// AN AGENT WITH NO SENSORS LOOKS EXACTLY LIKE A HEALTHY ONE.
//
// SetSensorCallbacks has eight callers and every one is a test: in
// production the ArousalAnalyst is constructed, registered on the bus and
// started with no inputs at all. It then fails silent — readSensorsLocked
// collects nothing, calculateArousalLevel returns (0, 0, 0), and no edge or
// orgasm is ever detected — so the feature does not exist while the server
// reports eight healthy agents.
//
// This does not invent a sensor. It makes the difference between "nothing
// is happening" and "nobody is looking" answerable, the same way
// HardwareFaultMonitored does for the guardian.
func TestAnArousalAnalystWithNoSensorsSaysSo(t *testing.T) {
	a := NewArousalAnalyst()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	if a.SensorsWired() {
		t.Error("an analyst with no callbacks claims to have sensors")
	}

	a.SetSensorCallbacks(
		func() (float64, error) { return 72, nil },
		nil, nil, nil, nil, nil,
	)

	if !a.SensorsWired() {
		t.Error("an analyst with a heart rate sensor says it has none")
	}
}
