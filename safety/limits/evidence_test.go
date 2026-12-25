package limits

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// The clinical working range for vacuum erection devices is 100-225 mmHg
// negative gauge pressure (5th International Consultation on Sexual Medicine,
// Sexual Medicine Reviews). These tests pin this package's ladder against that
// range so a future edit cannot quietly drift back below it.

// The enforced ceiling must never exceed the published consensus top. It is
// currently far below it because the sensor is the binding constraint; this
// test guards the direction a future change could go wrong.
func TestTheOperatingCeilingIsNotAboveTheEvidence(t *testing.T) {
	if MaxPressureStimulationMmHg > ClinicalRangeTopMmHg {
		t.Errorf("stimulation ceiling %.0f is above the published consensus top %.0f; there is no clinical evidence above this",
			MaxPressureStimulationMmHg, ClinicalRangeTopMmHg)
	}
}

// The whole enforced ladder must sit inside what the pressure channel can
// represent. A threshold above the rail can never fire: that was the real
// defect in the old 80 mmHg trip, which sat above the 78.8 mmHg rail.
func TestEveryEnforcedThresholdIsReadableBySensor(t *testing.T) {
	// Computed, NOT copied. A hand-written "78.78" here is the same failure as
	// the hand-written "180" that sat in two agent prompts and went stale the
	// hour the real constant changed. If the divider or the calibration moves,
	// this follows it; a literal would not.
	sensorCeilingMmHg := adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration())
	for _, c := range []struct {
		name string
		v    float64
	}{
		{"WarningThresholdMmHg", WarningThresholdMmHg},
		{"MaxPressureStimulationMmHg", MaxPressureStimulationMmHg},
		{"EmergencyStopPressureMmHg", EmergencyStopPressureMmHg},
	} {
		if c.v > sensorCeilingMmHg {
			t.Errorf("%s = %.1f is above the %.2f mmHg sensor rail; it can never fire", c.name, c.v, sensorCeilingMmHg)
		}
	}
}

// Records the gap honestly: the machine as built cannot reach a therapeutic
// pressure, because the sensor front end rails at about 78.8 mmHg and the
// published therapeutic floor is 100.
//
// THIS USED TO BE A t.Log, WHICH IS A TRIPWIRE THAT CANNOT TRIP. A safety
// test that can only ever pass is worse than no test: it occupies the place
// where the check should be and reports green while the thing it watches
// goes wrong.
//
// It fails now, and failing is the point. Every number in this package was
// chosen on the assumption that the sensor rail is the binding constraint.
// If the enforced ceiling ever reaches the clinical floor, that assumption
// has been broken by something — a sensor upgrade, a divider change, or a
// careless edit — and the whole ladder needs re-deriving rather than
// inheriting. A failing test is how that re-derivation gets forced instead
// of skipped.
func TestTheSensorCannotReachTheClinicalFloor(t *testing.T) {
	if MaxPressureStimulationMmHg >= ClinicalRangeFloorMmHg {
		t.Errorf("the enforced ceiling %.0f now reaches the clinical floor %.0f. "+
			"Every threshold in this package assumes the sensor rail binds below that floor; "+
			"that assumption no longer holds, so re-derive the ladder rather than inheriting it",
			MaxPressureStimulationMmHg, ClinicalRangeFloorMmHg)
	}
}

// The layers must fire in order: warn, then software ceiling, then hardware.
// A software ceiling at or above the trip means the e-stop acts first, which
// defeats having two layers.
func TestTheSafetyLadderIsOrdered(t *testing.T) {
	if !(WarningThresholdMmHg < MaxPressureStimulationMmHg) {
		t.Errorf("warning %.0f must be below the ceiling %.0f", WarningThresholdMmHg, MaxPressureStimulationMmHg)
	}
	if !(MaxPressureStimulationMmHg < EmergencyStopPressureMmHg) {
		t.Errorf("ceiling %.0f must be below the hardware trip %.0f", MaxPressureStimulationMmHg, EmergencyStopPressureMmHg)
	}
}

// A reading the machine must be able to act on cannot be outside the range the
// sensors call valid, or every over-pressure reads as a sensor fault.
func TestTheValidBandCoversTheTrip(t *testing.T) {
	if MaxValidPressure < EmergencyStopPressureMmHg {
		t.Errorf("valid band tops out at %.0f but the trip is %.0f; the trip pressure would read as a sensor fault",
			MaxValidPressure, EmergencyStopPressureMmHg)
	}
}

// The therapeutic constant was 50 mmHg, which is not a therapeutic pressure:
// the published therapeutic floor is 100 mmHg. The name said the opposite of
// the evidence.
func TestTheGentleCeilingIsBelowTheNormalOne(t *testing.T) {
	if !(MaxPressureTherapeuticMmHg < MaxPressureStimulationMmHg) {
		t.Errorf("gentle ceiling %.0f must be below the normal ceiling %.0f",
			MaxPressureTherapeuticMmHg, MaxPressureStimulationMmHg)
	}
}
