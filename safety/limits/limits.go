// Package limits holds the safety thresholds for the vacuum controller.
//
// Every value here is copied verbatim from the C++ reference implementation at
// /home/morris/apps/src/safety/SafetyConstants.h, with the source line noted.
// These are the figures the machine's safety behaviour was validated against.
// Changing one is a bug, not an improvement; limits_test.go fails if any drifts.
//
// Retuning any of these is a deliberate, separate decision — not something that
// happens during a port.
package limits

// Pressure limits, in mmHg.
const (
	// MaxPressureStimulationMmHg is the ceiling for stimulation use. (line 25)
	MaxPressureStimulationMmHg = 75.0
	// MaxPressureTherapeuticMmHg is the ceiling for therapeutic use. (line 29)
	MaxPressureTherapeuticMmHg = 50.0
	// WarningThresholdMmHg is where the system warns but keeps running. (line 32)
	WarningThresholdMmHg = 60.0
	// EmergencyStopPressureMmHg is the hard trip. Above this the machine enters
	// the spec 5.5 full-vent state and latches. (line 35)
	EmergencyStopPressureMmHg = 80.0
	// TissueDamageRiskMmHg is the figure the trip exists to stay far below. (line 39)
	TissueDamageRiskMmHg = 150.0
)

// Valid sensor range, in mmHg. A reading outside this is a sensor fault, not a
// pressure.
const (
	MinValidPressure = 0.0   // line 46
	MaxValidPressure = 200.0 // line 49
)

// Seal and detachment monitoring, in mmHg unless noted.
const (
	DefaultDetachmentThresholdMmHg = 50.0 // line 57
	DefaultHysteresisMmHg          = 5.0  // line 60
	MaxVacuumIncreasePercent       = 20.0 // line 63, percent
	MinSealPressureMmHg            = 10.0 // line 71
	CriticalSealThresholdMmHg      = 10.0 // line 75
	ArousalCompensationFactor      = 0.5  // line 79
	RapidLeakRateThreshold         = 5.0  // line 83, mmHg per sample
	AdaptiveThresholdMinArousal    = 0.3  // line 87
)

// Reseal attempt behaviour.
const (
	MaxResealAttempts       = 3    // line 94
	ResealAttemptDurationMs = 2000 // line 97
	ResealBasePumpPower     = 0.3  // line 100, fraction
	ResealPowerIncrement    = 0.2  // line 104, fraction
	ResealMaxPumpPower      = 0.95 // line 107, fraction
	ResealCooldownMs        = 500  // line 110
)

// Critical phase: the tightest timing the system has to meet.
const (
	CriticalPhaseResponseDelayMs   = 25   // line 117
	CriticalPhaseMaxVacuumIncrease = 30.0 // line 120, percent
	CriticalPhaseMonitoringRateHz  = 200  // line 123
)

// Monitoring rates and timeouts.
const (
	MonitoringIntervalMs           = 100  // line 130
	DefaultMonitoringRateHz        = 20   // line 133
	AntiDetachmentMonitoringRateHz = 100  // line 136
	SensorTimeoutMs                = 1000 // line 139
	AntiDetachmentResponseDelayMs  = 100  // line 142
)

// Error handling.
const (
	// MaxConsecutiveErrors is how many consecutive sensor read failures are
	// tolerated before the condition is treated as a fault. (line 149)
	MaxConsecutiveErrors = 3
	PressureHistorySize  = 10 // line 152
)
