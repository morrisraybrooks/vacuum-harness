package limits_test

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/safety/limits"
)

// ONE LADDER, IN ORDER. Every pressure in this machine is vacuum below
// atmosphere: 0 is open to air, higher is more grip. The whole system is
// only coherent if these sit in a known order, and until 2026-12-25 nothing
// checked that they did.
func TestThePressureLadderIsInOrder(t *testing.T) {
	rail := adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration())

	rungs := []struct {
		name string
		val  float64
	}{
		{"shell floor / min seal", limits.MinSealPressureMmHg},
		{"monitor hold", harness.MonitorHoldMmHg},
		{"shell ceiling / therapeutic max", limits.MaxPressureTherapeuticMmHg},
		{"warning", limits.WarningThresholdMmHg},
		{"insert ceiling / hard cap", limits.MaxPressureStimulationMmHg},
		{"emergency trip", limits.EmergencyStopPressureMmHg},
		{"sensor rail", rail},
	}
	for i := 1; i < len(rungs); i++ {
		if rungs[i].val <= rungs[i-1].val {
			t.Errorf("ladder out of order: %s (%.2f) is not above %s (%.2f)",
				rungs[i].name, rungs[i].val, rungs[i-1].name, rungs[i-1].val)
		}
	}
}

// THE EMERGENCY TRIP MUST BE REACHABLE, WITH ROOM TO SPARE.
//
// This is the defect this file was written for. The trip was 78.0 against a
// sensor that rails at 78.7836 — a margin of 0.78 mmHg, about ten ADC counts.
// A trip that can only fire when the sensor is essentially pinned is not a
// pressure trip; it is a railed-sensor detector wearing a pressure trip's
// name. Morris's cup doc says the trip is "intentionally unreachable by
// sensor", which is the opposite intent from a trip that fires 10 counts
// below the rail, and nobody could tell which the machine actually did.
func TestTheEmergencyTripIsReachableAndNotJustARailedSensor(t *testing.T) {
	rail := adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration())
	const wantMargin = 3.0

	if limits.EmergencyStopPressureMmHg >= rail {
		t.Fatalf("the trip (%.2f) is at or above the sensor rail (%.4f): it can never fire",
			limits.EmergencyStopPressureMmHg, rail)
	}
	if got := rail - limits.EmergencyStopPressureMmHg; got < wantMargin {
		t.Errorf("the trip is only %.2f mmHg below the rail (%.4f); want at least %.1f, "+
			"or it only fires on a pinned sensor", got, rail, wantMargin)
	}
}

// AND IT MUST SIT ABOVE THE HARD CAP WITH HEADROOM, so normal overshoot at
// the cap does not fire the emergency path.
func TestTheTripHasHeadroomAboveTheHardCap(t *testing.T) {
	const wantHeadroom = 3.0
	got := limits.EmergencyStopPressureMmHg - limits.MaxPressureStimulationMmHg
	if got < wantHeadroom {
		t.Errorf("the trip is only %.2f mmHg above the hard cap; want at least %.1f, "+
			"or overshoot at the cap trips the emergency path", got, wantHeadroom)
	}
}

// THE SHELL'S BAND MUST MATCH THE LADDER IT SITS IN. harness restates these
// rather than importing safety, so this is where the two are held together.
func TestTheShellBandMatchesTheLadder(t *testing.T) {
	if harness.ShellFloorMmHg != limits.MinSealPressureMmHg {
		t.Errorf("shell floor %.1f but min seal pressure %.1f; the floor IS the minimum seal",
			harness.ShellFloorMmHg, limits.MinSealPressureMmHg)
	}
	if harness.ShellCeilingMmHg != limits.MaxPressureTherapeuticMmHg {
		t.Errorf("shell ceiling %.1f but therapeutic max %.1f; they are the same rung",
			harness.ShellCeilingMmHg, limits.MaxPressureTherapeuticMmHg)
	}
}

// NO MODE PRESET MAY SIT OUTSIDE THE LADDER.
func TestEveryModePresetIsInsideTheLadder(t *testing.T) {
	for _, m := range harness.AllModes() {
		prof, err := harness.ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if prof.Low < 0 {
			t.Errorf("%s: low %.1f is negative", m, prof.Low)
		}
		if prof.High > limits.MaxPressureStimulationMmHg {
			t.Errorf("%s: high %.1f exceeds the hard cap %.1f",
				m, prof.High, limits.MaxPressureStimulationMmHg)
		}
		if prof.Low > prof.High {
			t.Errorf("%s: low %.1f above high %.1f", m, prof.Low, prof.High)
		}
	}
}
