package safety

import (
	"testing"

	"github.com/morris/vacuum-agents/config"
)

// I5: re-applying an unchanged config mid-session must never be refused.
// The vacuum ceiling used to be compared against the pressure ceiling, so a
// guardian whose vacuum limit was lower read its own config as an illegal
// raise.
func TestReapplyingAnUnchangedConfigMidSessionIsAllowed(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	c.Safety.PressureLimits.MaxVacuumMmHg = 40
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	a.SetSessionActive(true)

	if err := a.ApplyConfig(c); err != nil {
		t.Errorf("re-applying the very same config was refused: %v", err)
	}
}

// I5: vacuum must be settable below the pressure ceiling.
func TestVacuumHasItsOwnCeiling(t *testing.T) {
	a := NewSafetyGuardianAgent()
	c := config.Default()
	c.Safety.PressureLimits.MaxPressureMmHg = 70
	c.Safety.PressureLimits.MaxVacuumMmHg = 30
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if got := a.config.MaxVacuumMmHg; got != 30 {
		t.Errorf("vacuum ceiling = %v, want 30: it must be its own axis", got)
	}
	if got := a.config.MaxPressureMmHg; got != 70 {
		t.Errorf("pressure ceiling = %v, want 70", got)
	}
}

// I7: CheckIntervalMs is read by monitor() without the lock and the ticker is
// built once, so writing it live is both a race and a no-op. ApplyConfig must
// not touch the live value.
func TestApplyConfigDoesNotTouchTheLiveCheckInterval(t *testing.T) {
	a := NewSafetyGuardianAgent()
	before := a.config.CheckIntervalMs

	c := config.Default()
	c.Safety.SafetyFeatures.CheckIntervalMs = 250
	if err := a.ApplyConfig(c); err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if a.config.CheckIntervalMs != before {
		t.Errorf("check interval changed to %d; monitor() reads it unlocked and builds its ticker once, so a live write is a race and has no effect",
			a.config.CheckIntervalMs)
	}
	if got := a.PendingCheckIntervalMs(); got != 250 {
		t.Errorf("the requested interval was dropped entirely: got %d, want 250 held for next boot", got)
	}
}
