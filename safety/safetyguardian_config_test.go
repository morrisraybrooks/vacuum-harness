package safety

import (
	"reflect"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/config"
)

func TestNoMbarFieldSurvives(t *testing.T) {
	ty := reflect.TypeOf(SafetyConfig{})
	for i := 0; i < ty.NumField(); i++ {
		if strings.Contains(strings.ToLower(ty.Field(i).Name), "mbar") {
			t.Errorf("field %s still uses mbar; two pressure units is the bug this slice exists to remove", ty.Field(i).Name)
		}
	}
}

func TestApplyConfigSetsTheEnforcedCeiling(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if got := a.config.MaxPressureMmHg; got != 70 {
		t.Errorf("enforced ceiling = %v, want 70", got)
	}
}

func TestACeilingCannotRiseWhileASessionRuns(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 60
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	a.SetSessionActive(true)

	raised := c
	raised.Safety.PressureLimits.MaxPressureMmHg = 75
	if err := a.ApplyConfig(raised); err == nil {
		t.Error("a raised ceiling was accepted mid-session")
	}
	if got := a.config.MaxPressureMmHg; got != 60 {
		t.Errorf("ceiling moved to %v despite the refusal", got)
	}

	lowered := c
	lowered.Safety.PressureLimits.MaxPressureMmHg = 50
	if err := a.ApplyConfig(lowered); err != nil {
		t.Errorf("lowering a ceiling mid-session must always be allowed: %v", err)
	}
}

// A whole-file save with one illegal raise must be refused entire, so the
// caller cannot half-apply it.
func TestAMixedSaveIsRefusedWhole(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 60
	c.Safety.PressureLimits.WarningThresholdMmHg = 50
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	a.SetSessionActive(true)

	mixed := c
	mixed.Safety.PressureLimits.MaxPressureMmHg = 70      // illegal raise
	mixed.Safety.PressureLimits.WarningThresholdMmHg = 40 // legal lowering
	if err := a.ApplyConfig(mixed); err == nil {
		t.Fatal("a save containing an illegal raise was accepted")
	}
	if got := a.config.WarningPressureMmHg; got != 50 {
		t.Errorf("the legal half was applied anyway: warning threshold = %v, want 50", got)
	}
}
