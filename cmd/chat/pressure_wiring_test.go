package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/harness"
)

// A live session must not start blind. A sensor whose every pressure channel
// is railed or erroring is the case this whole subsystem exists to end.
func TestSensorCheckRefusesWhenEveryChannelIsFaulted(t *testing.T) {
	r := adc.NewFakeReader()
	for ch := 0; ch <= 2; ch++ {
		r.SetRaw(ch, adc.RailRaw)
	}
	if err := checkSensor(r); err == nil {
		t.Fatal("checkSensor = nil with every pressure channel railed; a live session would start blind")
	}
}

func TestSensorCheckRefusesWhenEveryChannelErrors(t *testing.T) {
	r := adc.NewFakeReader()
	for ch := 0; ch <= 2; ch++ {
		r.SetError(ch, errors.New("spi transfer"))
	}
	if err := checkSensor(r); err == nil {
		t.Fatal("checkSensor = nil with every channel erroring")
	}
}

func TestSensorCheckPassesWhenTheSensorReads(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(0, 12)
	r.SetPressure(1, 10)
	r.SetPressure(2, 11)
	if err := checkSensor(r); err != nil {
		t.Fatalf("checkSensor = %v, want nil", err)
	}
}

// One channel that cannot be READ is not a reason to refuse: supervision
// still has two sensors. One channel at the RAIL is, because that is a
// reading above where the sensor can measure, not missing data.
func TestSensorCheckPassesWithOneUnreadableChannel(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetError(0, errors.New("spi transfer"))
	r.SetPressure(1, 10)
	r.SetPressure(2, 11)
	if err := checkSensor(r); err != nil {
		t.Fatalf("checkSensor = %v, want nil with two channels reading", err)
	}
}

func TestSensorCheckRefusesOneRailedChannel(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, adc.RailRaw) // outer seal, off the top of the scale
	r.SetPressure(1, 10)
	r.SetPressure(2, 11)
	if err := checkSensor(r); err == nil {
		t.Fatal("checkSensor = nil with the outer seal at the rail; the session would start already past the stop threshold")
	}
}

func TestDryRunNeedsNoSensor(t *testing.T) {
	t.Setenv("HARDWARE_LIVE", "")
	_, mode, cleanup := selectExecutor()
	defer cleanup()
	if !strings.HasPrefix(mode, "DRY-RUN hardware") {
		t.Fatalf("mode = %q, want a DRY-RUN hardware mode", mode)
	}
}

// Finding 5: the config header was corrected to say warning_threshold_mmhg
// is read by a check, while the thresholds were const literals in this
// package. A number someone edits that silently does nothing, with a comment
// claiming it took effect, is worse than the honest old comment.
func TestThresholdsComeFromTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "harness.yaml")
	src, err := os.ReadFile("../../config/harness.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// A gentler ladder than the shipped 60/70.
	out := strings.Replace(string(src), "max_pressure_mmhg: 70", "max_pressure_mmhg: 65", 1)
	out = strings.Replace(out, "warning_threshold_mmhg: 60", "warning_threshold_mmhg: 50", 1)
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}

	th, err := pressureThresholds(path)
	if err != nil {
		t.Fatalf("pressureThresholds: %v", err)
	}
	if th.WarnMmHg != 50 {
		t.Errorf("WarnMmHg = %.1f, want 50 from the file", th.WarnMmHg)
	}
	if th.StopMmHg != 65 {
		t.Errorf("StopMmHg = %.1f, want 65 from the file", th.StopMmHg)
	}
}

func TestTheShippedConfigGivesTheDocumentedLadder(t *testing.T) {
	th, err := pressureThresholds("../../config/harness.yaml")
	if err != nil {
		t.Fatalf("pressureThresholds on the shipped config: %v", err)
	}
	if th.WarnMmHg != 60 || th.StopMmHg != 70 {
		t.Errorf("shipped ladder = %.1f/%.1f, want 60/70", th.WarnMmHg, th.StopMmHg)
	}
}

func TestAnAbsentConfigFallsBackToTheDefaultLadder(t *testing.T) {
	th, err := pressureThresholds(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatalf("pressureThresholds on an absent file: %v", err)
	}
	if th.WarnMmHg != harness.DefaultThresholds().WarnMmHg {
		t.Errorf("WarnMmHg = %.1f, want the default", th.WarnMmHg)
	}
}
