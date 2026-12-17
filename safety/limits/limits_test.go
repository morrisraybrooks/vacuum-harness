package limits_test

import (
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

// TestLimitsMatchCppSource pins every constant to the literal in
// /home/morris/apps/src/safety/SafetyConstants.h. A value that drifts from the
// C++ original is a bug, not an improvement (spec section 3, anti-goals).
func TestLimitsMatchCppSource(t *testing.T) {
	floats := []struct {
		name string
		got  float64
		want float64
	}{
		{"MaxPressureStimulationMmHg", limits.MaxPressureStimulationMmHg, 75.0},
		{"MaxPressureTherapeuticMmHg", limits.MaxPressureTherapeuticMmHg, 50.0},
		{"WarningThresholdMmHg", limits.WarningThresholdMmHg, 60.0},
		{"EmergencyStopPressureMmHg", limits.EmergencyStopPressureMmHg, 80.0},
		{"TissueDamageRiskMmHg", limits.TissueDamageRiskMmHg, 150.0},
		{"MinValidPressure", limits.MinValidPressure, 0.0},
		{"MaxValidPressure", limits.MaxValidPressure, 200.0},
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

// TestEmergencyStopBelowTissueDamage guards the ordering the thresholds imply:
// the trip must fire well before the tissue-damage figure, and above the warning.
func TestEmergencyStopBelowTissueDamage(t *testing.T) {
	if !(limits.WarningThresholdMmHg < limits.EmergencyStopPressureMmHg) {
		t.Errorf("warning %v must be below e-stop %v",
			limits.WarningThresholdMmHg, limits.EmergencyStopPressureMmHg)
	}
	if !(limits.EmergencyStopPressureMmHg < limits.TissueDamageRiskMmHg) {
		t.Errorf("e-stop %v must be below tissue damage %v",
			limits.EmergencyStopPressureMmHg, limits.TissueDamageRiskMmHg)
	}
	if !(limits.EmergencyStopPressureMmHg <= limits.MaxValidPressure) {
		t.Errorf("e-stop %v must be within valid range max %v",
			limits.EmergencyStopPressureMmHg, limits.MaxValidPressure)
	}
}
