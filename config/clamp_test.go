package config

import (
	"path/filepath"
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

func TestTheOldGoDefaultIsClampedToTheFloor(t *testing.T) {
	c := Default()
	// Above the top of the published clinical range (225 mmHg).
	c.Safety.PressureLimits.MaxPressureMmHg = 400.0
	clamps := c.ClampToFloor()

	if got := c.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure = %v, want %v", got, limits.MaxPressureStimulationMmHg)
	}
	if len(clamps) != 1 {
		t.Fatalf("got %d clamps, want 1: %+v", len(clamps), clamps)
	}
	if clamps[0].Requested != 400.0 || clamps[0].Applied != limits.MaxPressureStimulationMmHg {
		t.Errorf("the clamp record does not describe what happened: %+v", clamps[0])
	}
}

// A ceiling between the operating max and the e-stop trip is legal against
// the trip but leaves the software layer no room to act first, which defeats
// the point of having one.
func TestACeilingBelowTheTripButAboveTheMaxIsStillClamped(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = limits.EmergencyStopPressureMmHg - 1
	clamps := c.ClampToFloor()
	if got := c.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure = %v, want %v: the e-stop must never be the first thing to fire", got, limits.MaxPressureStimulationMmHg)
	}
	if len(clamps) != 1 {
		t.Errorf("got %d clamps, want 1", len(clamps))
	}
}

func TestLoweringACeilingIsNeverClamped(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 40.0
	c.Safety.PressureLimits.MaxVacuumMmHg = 40.0
	c.Safety.PressureLimits.WarningThresholdMmHg = 30.0
	if clamps := c.ClampToFloor(); len(clamps) != 0 {
		t.Errorf("lowering a ceiling was clamped: %+v", clamps)
	}
	if c.Safety.PressureLimits.MaxPressureMmHg != 40.0 {
		t.Error("a lowered ceiling was raised back to the floor")
	}
}

func TestInvertedLimitsAreReportedNotReordered(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MinPressureMmHg = 90
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	errs := c.Validate()
	if len(errs) == 0 {
		t.Fatal("a min above the max was accepted")
	}
	if c.Safety.PressureLimits.MinPressureMmHg != 90 {
		t.Error("Validate reordered the values; it must report, not repair")
	}
}

func TestAClampedValueIsNotSavedAsIfChosen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	c := Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 400.0
	if err := c.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, clamps, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(clamps) != 1 {
		t.Fatalf("the clamp disappeared on reload: %+v", clamps)
	}
	// Loading must not rewrite the file; the out-of-range request stays on
	// disk so the settings page can show what was asked for and refused.
	again, clamps2, err := Load(path)
	if err != nil || len(clamps2) != 1 {
		t.Errorf("a second load disagreed with the first: %+v %v", clamps2, err)
	}
	if again.Safety.PressureLimits.MaxPressureMmHg != limits.MaxPressureStimulationMmHg {
		t.Error("the clamp was not applied on the second load")
	}
}
