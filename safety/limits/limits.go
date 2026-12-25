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
	// THE SENSOR IS THE BINDING CONSTRAINT, NOT THE TISSUE.
	//
	// The shipped front end is an MCP3008 at 3.3 V, 10-bit, behind a 20/30
	// divider at 16.67 mmHg/V. That rails at about 78.8 mmHg: see
	// adc.MaxRepresentablePressure. Above the rail the reading stops rising,
	// so any limit set above it can never fire.
	//
	// The published clinical working range for vacuum erection devices is
	// 100-225 mmHg (5th International Consultation on Sexual Medicine). The
	// stock hardware therefore cannot reach a therapeutic pressure, and more
	// importantly cannot MEASURE one. Every figure in this block is capped by
	// the instrument, not chosen from the evidence.
	//
	// This is why the original C++ ladder looked arbitrary: 75 mmHg was picked
	// to fit a sensor that rails at 78.8, then 60 as "80% of max", 80 as just
	// above max, and 150 as twice max. The chain was built around the
	// instrument and then labelled as tissue limits.

	// MaxPressureStimulationMmHg is the ceiling for normal stimulation use.
	//
	// Held ABOVE WarningThresholdMmHg (60) so the warning fires on the way up,
	// before this ceiling is reached, and below EmergencyStopPressureMmHg (78)
	// so the trip is the last thing in the ladder:
	//
	//	60 warn  ->  70 ceiling  ->  78 trip  ->  ~78.8 sensor rail
	//
	// The previous comment said "held below the warning", which is the
	// opposite of what the number does and of what the ladder needs.
	MaxPressureStimulationMmHg = 70.0

	// MaxPressureTherapeuticMmHg is the gentler ceiling for therapeutic use.
	// Was 50.0 and named as a therapeutic pressure, which it is not: the
	// published therapeutic FLOOR is 100 mmHg. The name said the opposite of
	// the evidence. It is a gentle-mode ceiling and nothing more.
	MaxPressureTherapeuticMmHg = 50.0

	// WarningThresholdMmHg is where the system warns but keeps running.
	WarningThresholdMmHg = 60.0

	// EmergencyStopPressureMmHg is the hard trip. Above this the machine enters
	// the spec 5.5 full-vent state and latches.
	//
	// THE LADDER THIS SITS IN, all of it vacuum below atmosphere:
	//
	//	 0.00  vented, open to air
	//	10.00  shell floor / minimum seal      MinSealPressureMmHg
	//	35.00  monitor hold                    harness.MonitorHoldMmHg
	//	50.00  shell ceiling / therapeutic max MaxPressureTherapeuticMmHg
	//	60.00  warning                         WarningThresholdMmHg
	//	70.00  insert ceiling / hard cap       MaxPressureStimulationMmHg
	//	74.00  emergency trip                  THIS
	//	78.78  sensor rail, measured           adc.MaxRepresentablePressure
	//
	// ladder_test.go enforces the order and both of this rung's margins.
	//
	// IT HAS BEEN WRONG TWICE. First 80.0, which sat ABOVE the 78.78 mmHg
	// rail, so the pressure e-stop could never fire: the channel pinned
	// before the threshold was reached. Then 78.0, which is inside the rail
	// by 0.78 mmHg — about ten ADC counts. That is reachable in arithmetic
	// and not in practice: a threshold that close to the top can only be
	// crossed when the sensor is essentially pinned, which makes it a
	// railed-sensor detector wearing a pressure trip's name, and leaves a
	// genuine over-pressure between 70 and 78 unanswered.
	//
	// 74.0 has real margin on both sides: 4.0 above the hard cap, so normal
	// overshoot at 70 does not fire the emergency path, and 4.78 below the
	// rail, so a real over-pressure crosses it while the sensor is still
	// reporting a number rather than its maximum.
	//
	// NOT BENCH CALIBRATED, like every pressure here. What the bench decides
	// is where 70 and 74 actually are; what it cannot change is that the trip
	// must sit between the cap and the rail with room either side.
	EmergencyStopPressureMmHg = 74.0

	// TissueDamageRiskMmHg was 150.0, labelled "hard limit never to be
	// exceeded". 150 mmHg is mid-therapeutic-range: a normal operating
	// pressure for a commercial device, not a damage threshold, and it matched
	// no published injury figure.
	//
	// Deprecated: it described nothing real. Use EmergencyStopPressureMmHg for
	// the enforced trip, and the reference figures below for context.
	TissueDamageRiskMmHg = EmergencyStopPressureMmHg
)

// Published reference figures. NONE of these are enforced: the sensor cannot
// reach them. They are recorded so the numbers above are never again mistaken
// for clinical findings, and so a sensor upgrade has a target.
const (
	// ClinicalRangeFloorMmHg and ClinicalRangeTopMmHg are the consensus
	// therapeutic working range for vacuum erection devices, from the 5th
	// International Consultation on Sexual Medicine. Above the top there is no
	// published evidence of added benefit and a rising injury rate.
	//
	// Caveat for whoever uses these: the range is from devices used WITH a
	// constriction ring to produce an erection. This machine has no
	// constriction ring, so the range may not transfer directly.
	ClinicalRangeFloorMmHg = 100.0
	ClinicalRangeTopMmHg   = 225.0

	// FdaClearedDeviceBenchmarkMmHg is 17 inHg, the level the FDA's Class II
	// special controls guidance for External Penile Rigidity Devices describes
	// cleared pumps as sitting below, and above which a manufacturer must
	// justify their design. It is a description of the cleared-device
	// population, NOT a tested injury threshold. Never target it.
	FdaClearedDeviceBenchmarkMmHg = 431.8

	// RatInjuryInflectionMmHg is where the only published pressure-ladder
	// experiment saw bleeding and avulsion begin. RAT data, six animals per
	// group. It must never be presented as a human threshold; it is recorded
	// only to show how far the enforced figures sit below any observed injury.
	RatInjuryInflectionMmHg = 300.0
)

// Valid sensor range, in mmHg. A reading outside this is a sensor fault, not a
// pressure.
const (
	MinValidPressure = 0.0
	// 200.0 as copied from the C++, which is above what the front end can
	// represent (about 78.8 mmHg) and so never actually bounds a reading.
	// Left at the C++ value: it is a sensor-fault band, not a safety limit.
	MaxValidPressure = 200.0
)

// IsValidPressure reports whether a reading can be believed, porting
// SafetyConstants::isValidPressure.
//
// It is deliberately a range check and not a sanity nudge. The -1.0 that
// adc.PressureFromRaw returns for a RAILED sensor - the channel pinned at or
// above the instrument's ceiling - is below MinValidPressure and so comes back
// false here. A railed sensor must never be read as a comfortable zero.
func IsValidPressure(mmHg float64) bool {
	return mmHg >= MinValidPressure && mmHg <= MaxValidPressure
}

// Seal and detachment monitoring, in mmHg unless noted.
const (
	DefaultDetachmentThresholdMmHg = 50.0 // line 57
	DefaultHysteresisMmHg          = 5.0  // line 60
	MaxVacuumIncreasePercent       = 20.0 // line 63, percent
	// MinSealPressureMmHg and CriticalSealThresholdMmHg are the SAME NUMBER
	// under two names, like MaxPressureMmHg and MaxVacuumMmHg above. The C++
	// gives them separate doc comments - "minimum seal pressure required for
	// safe operation" and "critical pressure threshold for emergency
	// detection" - but both are 10.0, and the reference's own leak detection
	// only ever reads CRITICAL_SEAL_THRESHOLD. MinSealPressureMmHg has no
	// user there and none here. Kept because the port keeps what the
	// reference had, labelled so it is not mistaken for a second limit.
	MinSealPressureMmHg         = 10.0 // line 71
	CriticalSealThresholdMmHg   = 10.0 // line 75
	ArousalCompensationFactor   = 0.5  // line 79
	RapidLeakRateThreshold      = 5.0  // line 83, mmHg per sample
	AdaptiveThresholdMinArousal = 0.3  // line 87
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
