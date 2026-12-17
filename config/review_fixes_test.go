package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// C1: a one-character edit must not be able to kill the server.
// time.NewTicker(0) panics in a goroutine, where nothing can recover it.
func TestANonPositiveCheckIntervalIsClamped(t *testing.T) {
	for _, bad := range []int{0, -1, -5000} {
		c := Default()
		c.Safety.SafetyFeatures.CheckIntervalMs = bad
		clamps := c.ClampToFloor()
		if got := c.Safety.SafetyFeatures.CheckIntervalMs; got < MinCheckIntervalMs {
			t.Errorf("check_interval_ms %d stayed %d; time.NewTicker would panic", bad, got)
		}
		if len(clamps) != 1 {
			t.Errorf("check_interval_ms %d produced %d clamps, want 1", bad, len(clamps))
		}
	}
}

// I1: a ceiling checked once an hour is not a ceiling.
func TestAnAbsurdlySlowCheckIntervalIsClamped(t *testing.T) {
	c := Default()
	c.Safety.SafetyFeatures.CheckIntervalMs = 3600000
	clamps := c.ClampToFloor()
	if got := c.Safety.SafetyFeatures.CheckIntervalMs; got > MaxCheckIntervalMs {
		t.Errorf("check_interval_ms = %d, want at most %d: a 75 mmHg ceiling checked hourly is not a ceiling", got, MaxCheckIntervalMs)
	}
	if len(clamps) != 1 {
		t.Errorf("got %d clamps, want 1", len(clamps))
	}
}

// I1: min pressure was unbounded in both directions. A very negative value
// disables the low-pressure check with no record anywhere.
func TestAnUnreachableMinPressureIsClamped(t *testing.T) {
	c := Default()
	c.Safety.PressureLimits.MinPressureMmHg = -1000
	clamps := c.ClampToFloor()
	if got := c.Safety.PressureLimits.MinPressureMmHg; got < limitsMinValidPressure() {
		t.Errorf("min pressure = %v, want at least %v", got, limitsMinValidPressure())
	}
	if len(clamps) != 1 {
		t.Errorf("got %d clamps, want 1: silently disabling a check is the anti-goal", len(clamps))
	}
}

// I1: nothing reads these yet, but the next slice will inherit the floor.
func TestANonPositiveMonitoringRateIsClamped(t *testing.T) {
	c := Default()
	c.Calibration.SensorSettings.MonitoringRateHz = 0
	if clamps := c.ClampToFloor(); len(clamps) != 1 {
		t.Errorf("got %d clamps, want 1 for a zero monitoring rate", len(clamps))
	}
	if got := c.Calibration.SensorSettings.MonitoringRateHz; got < 1 {
		t.Errorf("monitoring rate = %d, want at least 1", got)
	}
}

// I3: the mechanism that rescues an omitted key must not also hide a typo.
// An operator who means to LOWER a ceiling and misspells the key currently
// gets the default back, silently.
func TestAMisspelledKeyIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	// Capital H: max_pressure_mmHg instead of max_pressure_mmhg.
	if err := os.WriteFile(path, []byte("safety:\n  pressure_limits:\n    max_pressure_mmHg: 40.0\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, _, err := Load(path)
	if err == nil {
		t.Fatal("a misspelled key was silently ignored; the operator meant to lower the ceiling to 40 and would have got 75")
	}
	if !strings.Contains(err.Error(), "max_pressure_mmHg") {
		t.Errorf("the error does not name the offending key: %v", err)
	}
}

// I2: the settings page loads, the user edits something unrelated and saves.
// The out-of-range request must not be silently rewritten as their choice.
func TestSavingAfterALoadDoesNotLaunderTheClamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.yaml")
	if err := os.WriteFile(path, []byte("safety:\n  pressure_limits:\n    max_pressure_mmhg: 400.0\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	loaded, clamps, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(clamps) != 1 {
		t.Fatalf("expected one clamp, got %+v", clamps)
	}

	// The settings page changes the font size and saves the whole config.
	loaded.Display.FontSettings.NormalPointSize = 22
	if err := loaded.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	_, clamps2, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(clamps2) != 1 {
		t.Error("the clamp vanished after an unrelated save: the page can no longer show what was refused")
	}
}

// M1: this must fail when the shipped file is missing, or it proves nothing.
func TestTheShippedConfigFileExists(t *testing.T) {
	if _, err := os.Stat("harness.yaml"); err != nil {
		t.Fatalf("config/harness.yaml is missing: %v", err)
	}
}
