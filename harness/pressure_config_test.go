package harness

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

func TestThresholdsFromConfigUsesTheFileValues(t *testing.T) {
	th, err := ThresholdsFromConfig(60, 70)
	if err != nil {
		t.Fatalf("ThresholdsFromConfig(60, 70): %v", err)
	}
	if th.WarnMmHg != 60 || th.StopMmHg != 70 {
		t.Errorf("got warn %.1f stop %.1f, want 60 and 70", th.WarnMmHg, th.StopMmHg)
	}
	if th.HysteresisMmHg != DefaultThresholds().HysteresisMmHg {
		t.Errorf("hysteresis = %.1f, want the default", th.HysteresisMmHg)
	}
}

func TestThresholdsFromConfigRefusesAStopAboveTheSensorRail(t *testing.T) {
	if _, err := ThresholdsFromConfig(60, 90); err == nil {
		t.Fatal("ThresholdsFromConfig(60, 90) = nil error; 90 mmHg is past where the sensor rails")
	}
}

func TestTightenLowersButNeverRaises(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)

	lower, err := ThresholdsFromConfig(50, 65)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Tighten(lower); err != nil {
		t.Fatalf("Tighten to (50, 65) = %v, want nil", err)
	}
	if got := s.Thresholds(); got.WarnMmHg != 50 || got.StopMmHg != 65 {
		t.Fatalf("after tighten: warn %.1f stop %.1f, want 50 and 65", got.WarnMmHg, got.StopMmHg)
	}

	higher, err := ThresholdsFromConfig(65, 70)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Tighten(higher); err == nil {
		t.Fatal("Tighten to (65, 70) = nil error; a threshold must not rise mid-session")
	}
	if got := s.Thresholds(); got.WarnMmHg != 50 {
		t.Errorf("warn = %.1f after a refused tighten, want 50 kept", got.WarnMmHg)
	}
}

func TestTightenRefusesWithoutApplyingEitherField(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)

	// Warn would tighten (60 -> 50) but stop would rise (70 -> 90) and is
	// invalid besides. Neither may be applied.
	bad := Thresholds{WarnMmHg: 50, StopMmHg: 90, HysteresisMmHg: 5, ClimbMmHgPerSec: 10}
	if err := s.Tighten(bad); err == nil {
		t.Fatal("Tighten with a raised stop = nil error")
	}
	got := s.Thresholds()
	if got.WarnMmHg != 60 || got.StopMmHg != 70 {
		t.Errorf("after a refused tighten: warn %.1f stop %.1f, want 60 and 70 untouched", got.WarnMmHg, got.StopMmHg)
	}
}

func TestTightenAcceptsAnEqualLadder(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	if err := s.Tighten(DefaultThresholds()); err != nil {
		t.Fatalf("Tighten to the same ladder = %v, want nil", err)
	}
}
