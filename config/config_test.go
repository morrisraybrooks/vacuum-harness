package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

func TestDefaultsMatchTheSafetyFloor(t *testing.T) {
	d := Default()
	if got := d.Safety.PressureLimits.MaxPressureMmHg; got != limits.MaxPressureStimulationMmHg {
		t.Errorf("max pressure default = %v, want %v (the C++ default and the floor agree on this)", got, limits.MaxPressureStimulationMmHg)
	}
	if got := d.Safety.PressureLimits.WarningThresholdMmHg; got != limits.WarningThresholdMmHg {
		t.Errorf("warning threshold default = %v, want %v", got, limits.WarningThresholdMmHg)
	}
	if got := d.Safety.PressureLimits.AntiDetachmentThresholdMmHg; got != limits.DefaultDetachmentThresholdMmHg {
		t.Errorf("anti-detachment default = %v, want %v", got, limits.DefaultDetachmentThresholdMmHg)
	}
}

func TestSaveThenLoadPreservesEveryField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	want := Default()
	want.Display.FontSettings.NormalPointSize = 18
	want.Safety.PressureLimits.MaxPressureMmHg = 70
	if err := want.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, clamps, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("a legal config was clamped: %+v", clamps)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip lost data:\n got %+v\nwant %+v", got, want)
	}
}

func TestLoadingAnAbsentFileGivesDefaults(t *testing.T) {
	got, clamps, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatalf("an absent config must mean defaults, not an error: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("defaults must not clamp themselves: %+v", clamps)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Error("an absent file did not produce the defaults")
	}
}

// A hand-edited file that omits a safety key must take the floor-compliant
// default, never Go's zero value: a zero ceiling makes every reading an
// overpressure.
func TestAnOmittedSafetyKeyTakesTheDefaultNotZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	if err := os.WriteFile(path, []byte("safety:\n  pressure_limits:\n    warning_threshold_mmhg: 55.0\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, _, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Safety.PressureLimits.MaxPressureMmHg != limits.MaxPressureStimulationMmHg {
		t.Errorf("omitted max pressure = %v, want the default %v",
			got.Safety.PressureLimits.MaxPressureMmHg, limits.MaxPressureStimulationMmHg)
	}
	if got.Safety.PressureLimits.WarningThresholdMmHg != 55.0 {
		t.Error("the key that WAS present was not honoured")
	}
}

func TestTheShippedConfigLoadsWithoutClamping(t *testing.T) {
	got, clamps, err := Load("harness.yaml")
	if err != nil {
		t.Fatalf("the shipped config does not load: %v", err)
	}
	if len(clamps) != 0 {
		t.Errorf("the shipped config violates the floor: %+v", clamps)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Error("harness.yaml has drifted from Default(); regenerate it")
	}
}
