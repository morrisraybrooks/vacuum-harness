// Package safety provides the safety monitoring agent
package safety

import (
	"github.com/morris/vacuum-agents/safety/limits"

	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/hardware/adc"
)

// =============================================================================
// Types
// =============================================================================

// SafetyState represents the current safety state
type SafetyState string

const (
	SafetyStateNormal    SafetyState = "normal"
	SafetyStateWarning   SafetyState = "warning"
	SafetyStateCritical  SafetyState = "critical"
	SafetyStateEmergency SafetyState = "emergency"
)

// stateRank orders the safety states by seriousness.
//
// SafetyState is a string type, and the state guard in performSafetyChecks
// used to be `if newState > a.state`, which compared those strings
// alphabetically:
//
//	critical < emergency < normal < warning
//
// So a guard written to escalate only did close to the opposite. Rising
// into critical or emergency was REFUSED from both normal and warning —
// the guardian could not reach either of its two most serious states — and
// falling from emergency or critical back to normal was ALLOWED, so it
// could leave them on its own during a routine check.
//
// An unrecognised state ranks below normal: a typo must not be able to park
// the guardian above emergency.
func stateRank(s SafetyState) int {
	switch s {
	case SafetyStateNormal:
		return 1
	case SafetyStateWarning:
		return 2
	case SafetyStateCritical:
		return 3
	case SafetyStateEmergency:
		return 4
	default:
		return 0
	}
}

// isWorse reports whether a is a more serious state than b. Equal states are
// not worse, so a routine check does not re-emit a state change every pass.
func isWorse(a, b SafetyState) bool {
	return stateRank(a) > stateRank(b)
}

// SafetyCheckType represents the type of safety check
type SafetyCheckType string

const (
	CheckHardwareFault  SafetyCheckType = "hardware_fault"
	CheckOverload       SafetyCheckType = "overload"
	CheckShortCircuit   SafetyCheckType = "short_circuit"
	CheckOverheat       SafetyCheckType = "overheat"
	CheckPressureLimit  SafetyCheckType = "pressure_limit"
	CheckVacuumLimit    SafetyCheckType = "vacuum_limit"
	CheckMotionExcess   SafetyCheckType = "motion_excess"
	CheckFluidLeak      SafetyCheckType = "fluid_leak"
	CheckManualOverride SafetyCheckType = "manual_override"
	CheckSoftwareError  SafetyCheckType = "software_error"
)

// SafetyLimit represents a safety limit configuration
type SafetyLimit struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit"`
	Enabled     bool    `json:"enabled"`
}

// SafetyViolation represents a detected safety violation
type SafetyViolation struct {
	ID             string           `json:"id"`
	CheckType      SafetyCheckType  `json:"checkType"`
	Description    string           `json:"description"`
	Severity       core.SafetyLevel `json:"severity"`
	Value          float64          `json:"value"`
	Limit          float64          `json:"limit"`
	Timestamp      time.Time        `json:"timestamp"`
	Acknowledged   bool             `json:"acknowledged"`
	AcknowledgedBy string           `json:"acknowledgedBy"`
	AcknowledgedAt time.Time        `json:"acknowledgedAt"`
}

// EmergencyStopReason represents the reason for an emergency stop
type EmergencyStopReason string

const (
	EStopHardwareFault   EmergencyStopReason = "hardware_fault"
	EStopUserRequest     EmergencyStopReason = "user_request"
	EStopSafetyViolation EmergencyStopReason = "safety_violation"
	EStopSoftwareCrash   EmergencyStopReason = "software_crash"
)

// emergencyStopReasonFrom classifies the reason carried on an emergency stop
// message.
//
// An UNRECOGNISED reason used to fall through to EStopUserRequest, so a stop
// nobody had a mapping for went into the permanent record as "the user asked
// to stop". That is worse than leaving it unlabelled: it names the wrong
// cause, and the person it names is the one the machine was holding. The
// anti-detachment monitor sends seal_monitor_error, which is how this was
// found - a seal that could not be restored was being logged as a user
// request.
//
// Anything unknown is a HARDWARE FAULT now. A stop raised by a component that
// did not explain itself is a machine problem by default, never a person's
// choice; only an explicit user_request is a user request.
func emergencyStopReasonFrom(reason string) EmergencyStopReason {
	switch reason {
	case string(EStopHardwareFault), "seal_monitor_error":
		return EStopHardwareFault
	case string(EStopUserRequest):
		return EStopUserRequest
	case string(EStopSafetyViolation):
		return EStopSafetyViolation
	case string(EStopSoftwareCrash):
		return EStopSoftwareCrash
	default:
		return EStopHardwareFault
	}
}

// =============================================================================
// Configuration
// =============================================================================

// SafetyConfig holds configuration for the SafetyGuardian
type SafetyConfig struct {
	// General
	Enabled         bool `json:"enabled"`
	CheckIntervalMs int  `json:"checkIntervalMs"`
	AutoRecover     bool `json:"autoRecover"`

	// Limits
	MaxPressureMmHg float64 `json:"maxPressureMmHg"`
	MinPressureMmHg float64 `json:"minPressureMmHg"`
	MaxVacuumMmHg   float64 `json:"maxVacuumMmHg"`
	// WarningPressureMmHg is the pressure at which the system warns but keeps
	// running. It is a pressure, unlike WarningThreshold below, which is a
	// fraction of 1.0 and unrelated.
	//
	// Nothing reads this yet. It is set from config so the value is carried,
	// but no check consults it; the warning path is for the slice that wires
	// the sensors.
	WarningPressureMmHg float64 `json:"warningPressureMmHg"`
	MaxIntensity        float64 `json:"maxIntensity"`
	MaxDurationMs       int     `json:"maxDurationMs"`
	MaxTensAmplitude    float64 `json:"maxTensAmplitude"`
	MaxTemperatureC     float64 `json:"maxTemperatureC"`
	MaxMotionViolations int     `json:"maxMotionViolations"`

	// Thresholds
	WarningThreshold  float64 `json:"warningThreshold"`
	CriticalThreshold float64 `json:"criticalThreshold"`

	// Actions
	StopOnCritical    bool `json:"stopOnCritical"`
	StopOnEmergency   bool `json:"stopOnEmergency"`
	NotifyOnWarning   bool `json:"notifyOnWarning"`
	NotifyOnCritical  bool `json:"notifyOnCritical"`
	NotifyOnEmergency bool `json:"notifyOnEmergency"`
}

// DefaultSafetyConfig returns a default configuration
func DefaultSafetyConfig() SafetyConfig {
	return SafetyConfig{
		Enabled:         true,
		CheckIntervalMs: 100,
		AutoRecover:     false,
		// The old mbar defaults converted to mmHg and were nearly twice the
		// e-stop trip: 200 mbar is 150.0 mmHg against a trip of 80. These are
		// the floor, which is also what the C++ shipped.
		MaxPressureMmHg:     limits.MaxPressureStimulationMmHg,
		MinPressureMmHg:     limits.MinValidPressure,
		MaxVacuumMmHg:       limits.MaxPressureStimulationMmHg,
		WarningPressureMmHg: limits.WarningThresholdMmHg,
		MaxIntensity:        1.0,
		MaxDurationMs:       10000,
		MaxTensAmplitude:    0.9,
		MaxTemperatureC:     80.0,
		MaxMotionViolations: 10,
		WarningThreshold:    0.8,
		CriticalThreshold:   0.9,
		StopOnCritical:      true,
		StopOnEmergency:     true,
		NotifyOnWarning:     true,
		NotifyOnCritical:    true,
		NotifyOnEmergency:   true,
	}
}

// =============================================================================
// Safety Guardian Agent
// =============================================================================

// SafetyGuardianAgent monitors system safety and can veto dangerous actions
type SafetyGuardianAgent struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config SafetyConfig

	// State
	state         SafetyState
	emergencyStop bool
	stopReason    EmergencyStopReason

	// Limits
	limits map[string]SafetyLimit

	// Violations
	violations     []SafetyViolation
	violationIndex int

	// Statistics
	checksPerformed int
	violationsFound int
	emergencyStops  int
	lastCheckTime   time.Time

	// Callbacks for hardware monitoring
	getPressureFunc         func() float64
	getVacuumFunc           func() float64
	getTemperatureFunc      func() float64
	sessionActive           bool
	pendingCheckIntervalMs  int
	getIntensityFunc        func() float64
	getMotionViolationsFunc func() int
	// getHardwareFaultFunc answers whether the machine itself has faulted.
	// Nil means nobody is looking, which is NOT the same as no fault.
	getHardwareFaultFunc func() (bool, string)
	emergencyStopFunc    func(reason EmergencyStopReason) bool
}

// NewSafetyGuardianAgent creates a new SafetyGuardianAgent
func NewSafetyGuardianAgent() *SafetyGuardianAgent {
	agent := &SafetyGuardianAgent{
		BaseAgent: core.NewBaseAgent(
			"safety_guardian",
			"Safety Guardian",
			"Monitors system safety and can veto dangerous actions",
		),
		config:         DefaultSafetyConfig(),
		state:          SafetyStateNormal,
		emergencyStop:  false,
		limits:         make(map[string]SafetyLimit),
		violations:     make([]SafetyViolation, 0),
		violationIndex: 0,
	}

	// Set agent properties
	config := agent.GetConfig()
	config.Priority = core.AgentPriorityCritical
	config.Enabled = true
	config.AutoStart = true
	agent.SetConfig(config)

	// Initialize limits
	agent.initializeLimits()

	return agent
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (a *SafetyGuardianAgent) Initialize(config core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(config); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.state = SafetyStateNormal
	a.emergencyStop = false
	a.violations = make([]SafetyViolation, 0)
	a.violationIndex = 0

	// Set up message handlers
	a.setupMessageHandlers()

	// Start monitoring
	go a.monitor()

	a.LogInfo("SafetyGuardianAgent initialized")
	return nil
}

// Start starts the agent
func (a *SafetyGuardianAgent) Start() error {
	if err := a.BaseAgent.Start(); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.state = SafetyStateNormal
	a.emergencyStop = false

	// Start periodic monitoring
	go a.monitor()

	a.LogInfo("SafetyGuardianAgent started - monitoring system safety")
	return nil
}

// Stop stops the agent
func (a *SafetyGuardianAgent) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.state = SafetyStateNormal
	a.emergencyStop = false

	return a.BaseAgent.Stop()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (a *SafetyGuardianAgent) SetConfig(config core.AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.BaseAgent.SetConfig(config)
}

// SetSafetyConfig sets the safety-specific configuration
func (a *SafetyGuardianAgent) SetSafetyConfig(config SafetyConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.config = config
	a.initializeLimits()
	a.LogInfo("Safety configuration updated")
}

// =============================================================================
// Hardware Integration
// =============================================================================

// SetHardwareCallbacks sets the hardware monitoring callbacks
func (a *SafetyGuardianAgent) SetHardwareCallbacks(
	getPressure func() float64,
	getVacuum func() float64,
	getTemperature func() float64,
	getIntensity func() float64,
	getMotionViolations func() int,
	emergencyStop func(reason EmergencyStopReason) bool,
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.getPressureFunc = getPressure
	a.getVacuumFunc = getVacuum
	a.getTemperatureFunc = getTemperature
	a.getIntensityFunc = getIntensity
	a.getMotionViolationsFunc = getMotionViolations
	a.emergencyStopFunc = emergencyStop

	a.LogInfo("Hardware callbacks set")
}

// =============================================================================
// Monitoring
// =============================================================================

func (a *SafetyGuardianAgent) monitor() {
	ticker := time.NewTicker(time.Duration(a.config.CheckIntervalMs) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			a.performSafetyChecks()
		}
	}
}

func (a *SafetyGuardianAgent) performSafetyChecks() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.checksPerformed++
	a.lastCheckTime = time.Now()

	// Skip checks if in emergency stop
	if a.emergencyStop {
		return
	}

	// Perform all safety checks
	checks := []struct {
		checkType SafetyCheckType
		checkFunc func() (bool, float64, string)
	}{
		{CheckPressureLimit, a.checkPressureLimit},
		{CheckVacuumLimit, a.checkVacuumLimit},
		{CheckOverheat, a.checkOverheat},
		{CheckHardwareFault, a.checkHardwareFault},
		{CheckMotionExcess, a.checkMotionExcess},
	}

	newState := SafetyStateNormal

	for _, check := range checks {
		if violated, value, description := check.checkFunc(); violated {
			violation := SafetyViolation{
				ID:          fmt.Sprintf("violation_%d", a.violationIndex),
				CheckType:   check.checkType,
				Description: description,
				Value:       value,
				Timestamp:   time.Now(),
			}

			// Determine severity
			severity := a.determineSeverity(check.checkType, value)
			violation.Severity = severity

			// Set limit based on check type
			violation.Limit = a.getLimit(check.checkType)

			a.violations = append(a.violations, violation)
			a.violationIndex++
			a.violationsFound++

			// Update state
			if isAtLeastAsSevere(severity, core.SafetyCritical) {
				newState = SafetyStateCritical
			} else if isAtLeastAsSevere(severity, core.SafetyHigh) {
				newState = SafetyStateWarning
			}

			// Log violation
			a.LogWarning(fmt.Sprintf("Safety violation: %s - %s (severity: %s, value: %.2f)",
				check.checkType, description, severity, value))

			// Check if we should trigger emergency stop
			if a.config.StopOnCritical && isAtLeastAsSevere(severity, core.SafetyCritical) {
				go a.triggerEmergencyStop(EStopSafetyViolation, description)
			}

			// Notify
			if a.config.NotifyOnWarning && isAtLeastAsSevere(severity, core.SafetyHigh) {
				a.notifyViolation(violation)
			}
		}
	}

	// Update state. Escalate only, by seriousness — never by the alphabet.
	if isWorse(newState, a.state) {
		a.state = newState
		a.emitStateChange()
	}

	// Auto-recover from warning state
	if a.config.AutoRecover && a.state == SafetyStateWarning {
		// Check if all violations are acknowledged
		allAcknowledged := true
		for _, v := range a.violations {
			if !v.Acknowledged {
				allAcknowledged = false
				break
			}
		}
		if allAcknowledged {
			a.state = SafetyStateNormal
			a.emitStateChange()
		}
	}
}

// =============================================================================
// Safety Checks
// =============================================================================

func (a *SafetyGuardianAgent) checkPressureLimit() (bool, float64, string) {
	if a.getPressureFunc == nil {
		return false, 0, ""
	}

	pressure := a.getPressureFunc()

	// A negative reading is the rail sentinel, not a pressure. It means the
	// channel is pinned at the top of its range: the vacuum is AT OR ABOVE
	// what the front end can represent (about 78.8 mmHg), which is past the
	// emergency stop, and the sensor can no longer tell us how far past.
	//
	// This is checked FIRST and on its own, because the ordinary comparisons
	// below get it exactly backwards: -1.0 is not greater than the ceiling,
	// and it IS less than the floor, so a sensor pinned at maximum suction
	// used to be reported as "Pressure below minimum" - too little vacuum.
	// The adc package warns about this trap in its own doc comment.
	if pressure < 0 {
		return true, pressure, fmt.Sprintf(
			"Pressure sensor railed: vacuum is at or above %.1f mmHg and can no longer be measured",
			adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration()))
	}

	if pressure > a.config.MaxPressureMmHg {
		return true, pressure, fmt.Sprintf("Pressure exceeds maximum (%.1f > %.1f mmHg)", pressure, a.config.MaxPressureMmHg)
	}

	if pressure < a.config.MinPressureMmHg {
		return true, pressure, fmt.Sprintf("Pressure below minimum (%.1f < %.1f mmHg)", pressure, a.config.MinPressureMmHg)
	}

	return false, pressure, ""
}

func (a *SafetyGuardianAgent) checkVacuumLimit() (bool, float64, string) {
	if a.getVacuumFunc == nil {
		return false, 0, ""
	}

	vacuum := a.getVacuumFunc()

	// Same rail sentinel as checkPressureLimit: a negative value means pinned
	// at maximum, never "no vacuum".
	if vacuum < 0 {
		return true, vacuum, fmt.Sprintf(
			"Vacuum sensor railed: vacuum is at or above %.1f mmHg and can no longer be measured",
			adc.MaxRepresentablePressure(adc.OuterSealChannel, adc.DefaultCalibration()))
	}

	if vacuum > a.config.MaxVacuumMmHg {
		return true, vacuum, fmt.Sprintf("Vacuum exceeds maximum (%.1f > %.1f mmHg)", vacuum, a.config.MaxVacuumMmHg)
	}

	return false, vacuum, ""
}

func (a *SafetyGuardianAgent) checkOverheat() (bool, float64, string) {
	if a.getTemperatureFunc == nil {
		return false, 0, ""
	}

	temperature := a.getTemperatureFunc()

	if temperature > a.config.MaxTemperatureC {
		return true, temperature, fmt.Sprintf("Temperature exceeds maximum (%.1f > %.1f °C)", temperature, a.config.MaxTemperatureC)
	}

	return false, temperature, ""
}

// checkHardwareFault asks the wired fault source whether the machine itself
// has faulted.
//
// It used to be `// For now, return false` with no source at all, while
// sitting in the check table beside four working checks — so the guardian
// ran five checks and answered "no hardware fault" every time, whatever the
// machine was doing. Unwired it now reports nothing, which is not the same
// claim; HardwareFaultMonitored says which of the two is happening.
func (a *SafetyGuardianAgent) checkHardwareFault() (bool, float64, string) {
	if a.getHardwareFaultFunc == nil {
		return false, 0, ""
	}

	faulted, description := a.getHardwareFaultFunc()
	if !faulted {
		return false, 0, ""
	}
	if description == "" {
		description = "hardware fault reported with no detail"
	}
	return true, 1, description
}

func (a *SafetyGuardianAgent) checkMotionExcess() (bool, float64, string) {
	if a.getMotionViolationsFunc == nil {
		return false, 0, ""
	}

	violations := a.getMotionViolationsFunc()

	if violations > a.config.MaxMotionViolations {
		return true, float64(violations), fmt.Sprintf("Too many motion violations (%d > %d)", violations, a.config.MaxMotionViolations)
	}

	return false, float64(violations), ""
}

// =============================================================================
// Veto System
// =============================================================================

// SetHardwareFaultCallback wires the source that says whether the machine
// itself has faulted — a sensor that will not answer, a line that will not
// move. Separate from SetHardwareCallbacks so wiring it does not churn that
// six-argument signature.
//
// Until this is called, checkHardwareFault reports nothing rather than
// reporting health; see HardwareFaultMonitored.
func (a *SafetyGuardianAgent) SetHardwareFaultCallback(getFault func() (bool, string)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.getHardwareFaultFunc = getFault
	a.LogInfo("Hardware fault source wired")
}

// HardwareFaultMonitored reports whether a fault source is wired at all.
//
// The distinction matters: "no fault" and "nobody is looking" are different
// answers, and the check used to give the first when it meant the second.
func (a *SafetyGuardianAgent) HardwareFaultMonitored() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.getHardwareFaultFunc != nil
}

// VetoRequest represents a request to veto an action
type VetoRequest struct {
	RequestID  string  `json:"requestId"`
	AgentID    string  `json:"agentId"`
	Action     string  `json:"action"`
	Intensity  float64 `json:"intensity"`
	DurationMs int     `json:"durationMs"`
	TargetID   string  `json:"targetId"`
	IsReward   bool    `json:"isReward"`
	Reason     string  `json:"reason"`
}

// VetoResponse represents the response to a veto request
type VetoResponse struct {
	RequestID   string           `json:"requestId"`
	Vetoed      bool             `json:"vetoed"`
	Reason      string           `json:"reason"`
	SafetyLevel core.SafetyLevel `json:"safetyLevel"`
	Timestamp   time.Time        `json:"timestamp"`
	AgentID     string           `json:"agentId"`
}

// VetAction vetoes an action if it's unsafe
func (a *SafetyGuardianAgent) VetAction(request VetoRequest) VetoResponse {
	a.mu.Lock()
	defer a.mu.Unlock()

	// NOTE ON ORDER. This used to begin with "Always allow rewards", which
	// returned approved before the emergency stop was checked, before the
	// TENS amplitude limit, before the duration limit and before the
	// critical-state check. A reward is not a different kind of electricity:
	// the shipped library contains reward_tens_gentle, a TENS shock in the
	// reward category at intensity 10.0 against a MaxTensAmplitude of 0.9,
	// and while that flag was read first, nothing looked at it.
	//
	// Every physical limit below now applies to rewards too. The latitude a
	// reward gets is over POLICY - the denial and state rules further down -
	// never over what the hardware is allowed to do to someone.

	// Check if system is in emergency stop
	if a.emergencyStop {
		return VetoResponse{
			RequestID:   request.RequestID,
			Vetoed:      true,
			Reason:      fmt.Sprintf("System in emergency stop: %s", a.stopReason),
			SafetyLevel: core.SafetyCritical,
			Timestamp:   time.Now(),
			AgentID:     a.GetID(),
		}
	}

	// Check specific action limits

	// TENS shock
	if request.Action == "tens_shock" {
		if request.Intensity > a.config.MaxTensAmplitude {
			return VetoResponse{
				RequestID:   request.RequestID,
				Vetoed:      true,
				Reason:      fmt.Sprintf("TENS intensity %.2f exceeds maximum %.2f", request.Intensity, a.config.MaxTensAmplitude),
				SafetyLevel: core.SafetyCritical,
				Timestamp:   time.Now(),
				AgentID:     a.GetID(),
			}
		}

		if request.DurationMs > a.config.MaxDurationMs {
			return VetoResponse{
				RequestID:   request.RequestID,
				Vetoed:      true,
				Reason:      fmt.Sprintf("TENS duration %d exceeds maximum %d", request.DurationMs, a.config.MaxDurationMs),
				SafetyLevel: core.SafetyHigh,
				Timestamp:   time.Now(),
				AgentID:     a.GetID(),
			}
		}
	}

	// Intensity increase
	if request.Action == "intensity_increase" {
		// Check current intensity
		if a.getIntensityFunc != nil {
			current := a.getIntensityFunc()
			newIntensity := current + request.Intensity
			if newIntensity > a.config.MaxIntensity {
				return VetoResponse{
					RequestID:   request.RequestID,
					Vetoed:      true,
					Reason:      fmt.Sprintf("Intensity would exceed maximum (%.2f + %.2f > %.2f)", current, request.Intensity, a.config.MaxIntensity),
					SafetyLevel: core.SafetyHigh,
					Timestamp:   time.Now(),
					AgentID:     a.GetID(),
				}
			}
		}
	}

	// Time extension
	if request.Action == "denial_extension" {
		if request.DurationMs > a.config.MaxDurationMs {
			return VetoResponse{
				RequestID:   request.RequestID,
				Vetoed:      true,
				Reason:      fmt.Sprintf("Extension duration %d exceeds maximum %d", request.DurationMs, a.config.MaxDurationMs),
				SafetyLevel: core.SafetyMedium,
				Timestamp:   time.Now(),
				AgentID:     a.GetID(),
			}
		}
	}

	// Past this point the physical limits have all been applied, so a reward
	// may be let through the policy rules below.
	if request.IsReward {
		return VetoResponse{
			RequestID:   request.RequestID,
			Vetoed:      false,
			Reason:      "Reward, within hardware limits",
			SafetyLevel: core.SafetyNone,
			Timestamp:   time.Now(),
			AgentID:     a.GetID(),
		}
	}

	// Check system state
	if a.state == SafetyStateCritical || a.state == SafetyStateEmergency {
		return VetoResponse{
			RequestID:   request.RequestID,
			Vetoed:      true,
			Reason:      fmt.Sprintf("System in %s state", a.state),
			SafetyLevel: core.SafetyCritical,
			Timestamp:   time.Now(),
			AgentID:     a.GetID(),
		}
	}

	// No veto
	return VetoResponse{
		RequestID:   request.RequestID,
		Vetoed:      false,
		Reason:      "Action approved",
		SafetyLevel: core.SafetyNone,
		Timestamp:   time.Now(),
		AgentID:     a.GetID(),
	}
}

// =============================================================================
// Emergency Stop
// =============================================================================

// TriggerEmergencyStop triggers an emergency stop
func (a *SafetyGuardianAgent) TriggerEmergencyStop(reason EmergencyStopReason) bool {
	return a.triggerEmergencyStop(reason, "")
}

func (a *SafetyGuardianAgent) triggerEmergencyStop(reason EmergencyStopReason, description string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.emergencyStop {
		return false // Already stopped
	}

	a.emergencyStop = true
	a.stopReason = reason
	a.state = SafetyStateEmergency
	a.emergencyStops++

	// Log emergency stop
	a.LogError(fmt.Sprintf("EMERGENCY STOP: %s - %s", reason, description))

	// Trigger callback if set
	if a.emergencyStopFunc != nil {
		if !a.emergencyStopFunc(reason) {
			a.LogError("Failed to execute emergency stop callback")
		}
	}

	// Notify all agents
	a.emitEmergencyStop(reason, description)

	return true
}

// ClearEmergencyStop clears the emergency stop
func (a *SafetyGuardianAgent) ClearEmergencyStop() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.emergencyStop = false
	a.state = SafetyStateNormal
	a.stopReason = ""

	a.LogInfo("Emergency stop cleared")
	a.emitStateChange()
}

// IsEmergencyStop returns true if system is in emergency stop
func (a *SafetyGuardianAgent) IsEmergencyStop() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.emergencyStop
}

// GetEmergencyStopReason returns the reason for the emergency stop
func (a *SafetyGuardianAgent) GetEmergencyStopReason() EmergencyStopReason {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.stopReason
}

// =============================================================================
// Violation Management
// =============================================================================

// GetViolations returns all safety violations
func (a *SafetyGuardianAgent) GetViolations() []SafetyViolation {
	a.mu.RLock()
	defer a.mu.RUnlock()

	violations := make([]SafetyViolation, len(a.violations))
	copy(violations, a.violations)
	return violations
}

// GetActiveViolations returns unacknowledged violations
func (a *SafetyGuardianAgent) GetActiveViolations() []SafetyViolation {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var active []SafetyViolation
	for _, v := range a.violations {
		if !v.Acknowledged {
			active = append(active, v)
		}
	}
	return active
}

// AcknowledgeViolation acknowledges a safety violation
func (a *SafetyGuardianAgent) AcknowledgeViolation(violationID, acknowledgedBy string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	for i, v := range a.violations {
		if v.ID == violationID {
			a.violations[i].Acknowledged = true
			a.violations[i].AcknowledgedBy = acknowledgedBy
			a.violations[i].AcknowledgedAt = time.Now()

			a.LogInfo(fmt.Sprintf("Violation %s acknowledged by %s", violationID, acknowledgedBy))

			// Check if we can auto-recover
			if a.config.AutoRecover && a.state == SafetyStateWarning {
				allAcknowledged := true
				for _, v := range a.violations {
					if !v.Acknowledged {
						allAcknowledged = false
						break
					}
				}
				if allAcknowledged {
					a.state = SafetyStateNormal
					a.emitStateChange()
				}
			}

			return true
		}
	}

	return false
}

// ClearViolations clears all violations
func (a *SafetyGuardianAgent) ClearViolations() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.violations = make([]SafetyViolation, 0)
	a.violationIndex = 0

	// Auto-recover if in warning state
	if a.state == SafetyStateWarning {
		a.state = SafetyStateNormal
		a.emitStateChange()
	}

	a.LogInfo("All violations cleared")
}

// =============================================================================
// State Management
// =============================================================================

// GetState returns the current safety state
func (a *SafetyGuardianAgent) GetSafetyState() SafetyState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.state
}

// IsSafe returns true if system is in normal state
func (a *SafetyGuardianAgent) IsSafe() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.state == SafetyStateNormal
}

// =============================================================================
// Limit Management
// =============================================================================

func (a *SafetyGuardianAgent) initializeLimits() {
	a.limits = map[string]SafetyLimit{
		"pressure_max": {
			Name:        "Maximum Pressure",
			Description: "Maximum allowed pressure in mmHg",
			Value:       a.config.MaxPressureMmHg,
			Unit:        "mmHg",
			Enabled:     true,
		},
		"pressure_min": {
			Name:        "Minimum Pressure",
			Description: "Minimum allowed pressure in mmHg",
			Value:       a.config.MinPressureMmHg,
			Unit:        "mmHg",
			Enabled:     true,
		},
		"vacuum_max": {
			Name:        "Maximum Vacuum",
			Description: "Maximum allowed vacuum in mmHg",
			Value:       a.config.MaxVacuumMmHg,
			Unit:        "mmHg",
			Enabled:     true,
		},
		"intensity_max": {
			Name:        "Maximum Intensity",
			Description: "Maximum allowed intensity",
			Value:       a.config.MaxIntensity,
			Unit:        "",
			Enabled:     true,
		},
		"tens_max": {
			Name:        "Maximum TENS Amplitude",
			Description: "Maximum allowed TENS amplitude",
			Value:       a.config.MaxTensAmplitude,
			Unit:        "",
			Enabled:     true,
		},
		"temperature_max": {
			Name:        "Maximum Temperature",
			Description: "Maximum allowed temperature in Celsius",
			Value:       a.config.MaxTemperatureC,
			Unit:        "°C",
			Enabled:     true,
		},
		"motion_violations_max": {
			Name:        "Maximum Motion Violations",
			Description: "Maximum allowed motion violations",
			Value:       float64(a.config.MaxMotionViolations),
			Unit:        "count",
			Enabled:     true,
		},
	}
}

func (a *SafetyGuardianAgent) getLimit(checkType SafetyCheckType) float64 {
	switch checkType {
	case CheckPressureLimit:
		return a.limits["pressure_max"].Value
	case CheckVacuumLimit:
		return a.limits["vacuum_max"].Value
	case CheckOverheat:
		return a.limits["temperature_max"].Value
	case CheckMotionExcess:
		return a.limits["motion_violations_max"].Value
	default:
		return 0
	}
}

// isAtLeastAsSevere reports whether level is at least as severe as threshold.
//
// core.SafetyLevel counts DOWN: SafetyCritical is 0 and SafetyNone is 4, so a
// lower number is a worse problem. Every comparison here was originally
// written "severity >= core.SafetyCritical", which is ">= 0" - true for every
// level there is. The effects were that every violation, SafetyNone included,
// triggered an emergency stop, and that "severity >= core.SafetyHigh" made a
// CRITICAL violation the only one that never notified.
//
// Comparing levels through this function instead of with an operator is the
// point: the right operator here reads as the wrong one.
func isAtLeastAsSevere(level, threshold core.SafetyLevel) bool {
	return level <= threshold
}

func (a *SafetyGuardianAgent) determineSeverity(checkType SafetyCheckType, value float64) core.SafetyLevel {
	// A HARDWARE FAULT IS NOT A MAGNITUDE. It is binary: the machine either
	// answered or it did not, so the ratio arithmetic below has nothing to
	// work with. getLimit has no limit for it, which meant it fell into the
	// `limit <= 0` branch and graded SafetyNone — the gentlest grade there
	// is — so even once the check could fire, the state never moved and
	// StopOnCritical never saw it. A machine that has faulted is critical,
	// on the same reasoning as the railed-sensor case below.
	if checkType == CheckHardwareFault {
		return core.SafetyCritical
	}

	limit := a.getLimit(checkType)
	if limit <= 0 {
		return core.SafetyNone
	}

	// The rail sentinel is not a measurement, so the ratio below is meaningless
	// for it: -1.0 / 70.0 is negative, which fell through to SafetyLow - the
	// gentlest grade, for the most dangerous reading the machine can produce.
	// A railed sensor on a pressure or vacuum channel is always critical.
	if value < 0 && (checkType == CheckPressureLimit || checkType == CheckVacuumLimit) {
		return core.SafetyCritical
	}

	// Calculate how far over the limit we are
	ratio := value / limit

	// Determine severity based on ratio
	if ratio > 1.5 {
		return core.SafetyCritical
	} else if ratio > 1.2 {
		return core.SafetyHigh
	} else if ratio > 1.0 {
		return core.SafetyMedium
	}

	return core.SafetyLow
}

// =============================================================================
// Message Handlers
// =============================================================================

func (a *SafetyGuardianAgent) setupMessageHandlers() {
	// Handle safety veto requests
	a.OnMessage(core.MessageSafetyVeto, func(msg *core.AgentMessage) {
		a.handleVetoRequest(msg)
	})

	// Handle emergency stop requests
	a.OnMessage(core.MessageEmergencyStop, func(msg *core.AgentMessage) {
		a.handleEmergencyStop(msg)
	})

	// Handle ping
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, a.GetID())
		a.SendMessage(pong)
	})
}

func (a *SafetyGuardianAgent) handleVetoRequest(msg *core.AgentMessage) {
	var request VetoRequest

	if err := msg.GetPayload(&request); err != nil {
		a.LogError(fmt.Sprintf("Failed to parse veto request: %v", err))
		return
	}

	response := a.VetAction(request)

	// Send response back to requesting agent
	respMsg := core.NewAgentMessage("safety_veto_response", a.GetID()).
		WithReceiver(msg.Sender).
		WithPayload(response)

	a.SendMessage(respMsg)
}

func (a *SafetyGuardianAgent) handleEmergencyStop(msg *core.AgentMessage) {
	var data struct {
		Reason string `json:"reason"`
	}

	if err := msg.GetPayload(&data); err != nil {
		a.LogError(fmt.Sprintf("Failed to parse emergency stop: %v", err))
		return
	}

	a.TriggerEmergencyStop(emergencyStopReasonFrom(data.Reason))
}

// =============================================================================
// Event Emission
// =============================================================================

func (a *SafetyGuardianAgent) emitStateChange() {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("safety_state_change", a.GetID()).
		WithPayload(map[string]interface{}{
			"state":     a.state,
			"emergency": a.emergencyStop,
			"reason":    a.stopReason,
		})

	a.GetMessageBus().Broadcast(msg)
}

func (a *SafetyGuardianAgent) emitEmergencyStop(reason EmergencyStopReason, description string) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageEmergencyStop, a.GetID()).
		WithPayload(map[string]interface{}{
			"reason":      reason,
			"description": description,
			"timestamp":   time.Now().Format(time.RFC3339),
		})

	a.GetMessageBus().Broadcast(msg)
}

func (a *SafetyGuardianAgent) notifyViolation(violation SafetyViolation) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("safety_violation", a.GetID()).
		WithPayload(violation)

	a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Statistics
// =============================================================================

// GetStats returns safety statistics
type SafetyStats struct {
	ChecksPerformed  int
	ViolationsFound  int
	EmergencyStops   int
	LastCheckTime    time.Time
	CurrentState     SafetyState
	Violations       int
	ActiveViolations int
}

func (a *SafetyGuardianAgent) GetStats() SafetyStats {
	a.mu.RLock()
	defer a.mu.RUnlock()

	activeCount := 0
	for _, v := range a.violations {
		if !v.Acknowledged {
			activeCount++
		}
	}

	return SafetyStats{
		ChecksPerformed:  a.checksPerformed,
		ViolationsFound:  a.violationsFound,
		EmergencyStops:   a.emergencyStops,
		LastCheckTime:    a.lastCheckTime,
		CurrentState:     a.state,
		Violations:       len(a.violations),
		ActiveViolations: activeCount,
	}
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (a *SafetyGuardianAgent) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageSafetyVeto,
			core.MessageEmergencyStop,
			core.MessagePing,
		},
		ProvidedServices: []string{
			"safety_monitoring",
			"veto_decision",
			"emergency_stop",
			"violation_tracking",
		},
		RequiredServices: []string{},
		Dependencies:     []string{},
		IsSingleton:      true,
	}
}

// Helper function
func init() {
	// Seed random for use in safety checks
	rand.Seed(time.Now().UnixNano())
}

// Prevent unused import warning
var _ = log.Println
