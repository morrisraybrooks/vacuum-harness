package harness

import (
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

func TestRungForBoundaries(t *testing.T) {
	th := DefaultThresholds()
	for _, tc := range []struct {
		mmHg float64
		want Rung
	}{
		{59.9, RungWatching},
		{60.0, RungBackedOff}, // at or above: the boundary belongs to backing off
		{60.1, RungBackedOff},
		{69.9, RungBackedOff},
		{70.0, RungStopping},
		{70.1, RungStopping},
	} {
		if got := th.RungFor(tc.mmHg, RungWatching); got != tc.want {
			t.Errorf("RungFor(%.1f, watching) = %v, want %v", tc.mmHg, got, tc.want)
		}
	}
}

func TestRungForHysteresisHoldsUntilBelowFiftyFive(t *testing.T) {
	th := DefaultThresholds()
	for _, tc := range []struct {
		mmHg float64
		want Rung
	}{
		{59.0, RungBackedOff},
		{55.0, RungBackedOff}, // the band is exclusive: 55 is not yet clear
		{54.9, RungWatching},
	} {
		if got := th.RungFor(tc.mmHg, RungBackedOff); got != tc.want {
			t.Errorf("RungFor(%.1f, backed_off) = %v, want %v", tc.mmHg, got, tc.want)
		}
	}
}

func TestRungForNeverLeavesStopping(t *testing.T) {
	th := DefaultThresholds()
	if got := th.RungFor(0.0, RungStopping); got != RungStopping {
		t.Errorf("RungFor(0, stopping) = %v, want stopping: the rung is terminal", got)
	}
}

func TestValidateRefusesAStopAtTheDaemonsThreshold(t *testing.T) {
	th := Thresholds{WarnMmHg: 60, StopMmHg: limits.EmergencyStopPressureMmHg, HysteresisMmHg: 5, ClimbMmHgPerSec: 10}
	if err := th.Validate(); err == nil {
		t.Fatalf("Validate() = nil for a stop at %.1f; that threshold belongs to cmd/estop and the front end rails just above it", limits.EmergencyStopPressureMmHg)
	}
}

func TestValidateRefusesWarnAboveStop(t *testing.T) {
	th := Thresholds{WarnMmHg: 71, StopMmHg: 70, HysteresisMmHg: 5, ClimbMmHgPerSec: 10}
	if err := th.Validate(); err == nil {
		t.Fatal("Validate() = nil with warn above stop")
	}
}

func TestDefaultThresholdsAreValid(t *testing.T) {
	if err := DefaultThresholds().Validate(); err != nil {
		t.Fatalf("DefaultThresholds().Validate() = %v, want nil", err)
	}
}

func TestRungStrings(t *testing.T) {
	for r, want := range map[Rung]string{
		RungWatching:  "watching",
		RungBackedOff: "backed_off",
		RungStopping:  "stopping",
	} {
		if got := r.String(); got != want {
			t.Errorf("Rung(%d).String() = %q, want %q", int(r), got, want)
		}
	}
}
