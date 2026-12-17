package limits_test

import (
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

// TestLimitsMatchCppSource pins every constant to the literal in
// /home/morris/apps/src/safety/SafetyConstants.h.
//
// The PRESSURE LADDER is deliberately no longer among them. The C++ figures
// were unsourced: SafetyConstants.h derives 60 as "80% of max", 80 as just
// above max, and 150 as twice max, with nothing behind the 75 the whole chain
// hangs off. 75 mmHg is below the published clinical floor of 100 mmHg, so a
// commercial FDA-cleared pump at its gentlest setting exceeded the ceiling and
// would have tripped the e-stop during normal operation.
//
// The ladder now follows the published range instead; see evidence_test.go.
// Every other constant is still pinned to the C++, because those were copied
// with line references and nothing has shown them to be wrong.
func TestLimitsMatchCppSource(t *testing.T) {
	floats := []struct {
		name string
		got  float64
		want float64
	}{
		{"MinValidPressure", limits.MinValidPressure, 0.0},
		{"MaxValidPressure", limits.MaxValidPressure, 200.0},
		{"MaxPressureTherapeuticMmHg", limits.MaxPressureTherapeuticMmHg, 50.0},
		{"WarningThresholdMmHg", limits.WarningThresholdMmHg, 60.0},
		{"DefaultDetachmentThresholdMmHg", limits.DefaultDetachmentThresholdMmHg, 50.0},
		{"DefaultHysteresisMmHg", limits.DefaultHysteresisMmHg, 5.0},
		{"MaxVacuumIncreasePercent", limits.MaxVacuumIncreasePercent, 20.0},
		{"MinSealPressureMmHg", limits.MinSealPressureMmHg, 10.0},
		{"CriticalSealThresholdMmHg", limits.CriticalSealThresholdMmHg, 10.0},
		{"ArousalCompensationFactor", limits.ArousalCompensationFactor, 0.5},
		{"RapidLeakRateThreshold", limits.RapidLeakRateThreshold, 5.0},
		{"AdaptiveThresholdMinArousal", limits.AdaptiveThresholdMinArousal, 0.3},
		{"ResealBasePumpPower", limits.ResealBasePumpPower, 0.3},
		{"ResealPowerIncrement", limits.ResealPowerIncrement, 0.2},
		{"ResealMaxPumpPower", limits.ResealMaxPumpPower, 0.95},
		{"CriticalPhaseMaxVacuumIncrease", limits.CriticalPhaseMaxVacuumIncrease, 30.0},
	}
	for _, c := range floats {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v (SafetyConstants.h)", c.name, c.got, c.want)
		}
	}

	ints := []struct {
		name string
		got  int
		want int
	}{
		{"MaxResealAttempts", limits.MaxResealAttempts, 3},
		{"ResealAttemptDurationMs", limits.ResealAttemptDurationMs, 2000},
		{"ResealCooldownMs", limits.ResealCooldownMs, 500},
		{"CriticalPhaseResponseDelayMs", limits.CriticalPhaseResponseDelayMs, 25},
		{"CriticalPhaseMonitoringRateHz", limits.CriticalPhaseMonitoringRateHz, 200},
		{"MonitoringIntervalMs", limits.MonitoringIntervalMs, 100},
		{"DefaultMonitoringRateHz", limits.DefaultMonitoringRateHz, 20},
		{"AntiDetachmentMonitoringRateHz", limits.AntiDetachmentMonitoringRateHz, 100},
		{"SensorTimeoutMs", limits.SensorTimeoutMs, 1000},
		{"AntiDetachmentResponseDelayMs", limits.AntiDetachmentResponseDelayMs, 100},
		{"MaxConsecutiveErrors", limits.MaxConsecutiveErrors, 3},
		{"PressureHistorySize", limits.PressureHistorySize, 10},
	}
	for _, c := range ints {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v (SafetyConstants.h)", c.name, c.got, c.want)
		}
	}
}

// TestEmergencyStopOrdering guards the ordering the thresholds imply.
//
// The old version asserted the trip was below TissueDamageRiskMmHg (150). That
// premise is gone: 150 mmHg turned out to be a normal operating pressure, not
// a damage figure, so "below tissue damage" was never the guarantee it looked
// like. The trip is now above the software never-exceed, so the gentler layer
// always acts first.
func TestEmergencyStopOrdering(t *testing.T) {
	if !(limits.WarningThresholdMmHg < limits.EmergencyStopPressureMmHg) {
		t.Errorf("warning %v must be below e-stop %v",
			limits.WarningThresholdMmHg, limits.EmergencyStopPressureMmHg)
	}
	if !(limits.MaxPressureStimulationMmHg < limits.EmergencyStopPressureMmHg) {
		t.Errorf("operating ceiling %v must be below the hardware trip %v",
			limits.MaxPressureStimulationMmHg, limits.EmergencyStopPressureMmHg)
	}
	if !(limits.EmergencyStopPressureMmHg < limits.FdaClearedDeviceBenchmarkMmHg) {
		t.Errorf("e-stop %v must stay below the FDA cleared-device benchmark %v",
			limits.EmergencyStopPressureMmHg, limits.FdaClearedDeviceBenchmarkMmHg)
	}
	if !(limits.EmergencyStopPressureMmHg <= limits.MaxValidPressure) {
		t.Errorf("e-stop %v must be within valid range max %v",
			limits.EmergencyStopPressureMmHg, limits.MaxValidPressure)
	}
}
