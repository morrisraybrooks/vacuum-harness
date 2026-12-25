// Package motion provides motion detection and violation identification
package motion

import (
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// MotionData represents a single motion sensor reading
type MotionData struct {
	TimestampMs   int64   `json:"timestampMs"`
	AccelerationX float64 `json:"accelerationX"`
	AccelerationY float64 `json:"accelerationY"`
	AccelerationZ float64 `json:"accelerationZ"`
	AngularVelX   float64 `json:"angularVelX"`
	AngularVelY   float64 `json:"angularVelY"`
	AngularVelZ   float64 `json:"angularVelZ"`
	OrientationX  float64 `json:"orientationX"` // Roll
	OrientationY  float64 `json:"orientationY"` // Pitch
	OrientationZ  float64 `json:"orientationZ"` // Yaw
	Confidence    float64 `json:"confidence"`   // 0.0 - 1.0
	IsValid       bool    `json:"isValid"`
}

// MotionPattern represents a pattern to detect
type MotionPattern struct {
	Name              string        `json:"name"`
	Description       string        `json:"description"`
	MatchThreshold    float64       `json:"matchThreshold"` // 0.0 - 1.0
	MinDurationMs     int           `json:"minDurationMs"`  // milliseconds
	MaxDurationMs     int           `json:"maxDurationMs"`  // milliseconds
	Weight            float64       `json:"weight"`         // Pattern weight
	Enabled           bool          `json:"enabled"`
	IsViolation       bool          `json:"isViolation"`       // Whether this pattern is a violation
	ViolationSeverity SeverityLevel `json:"violationSeverity"` // Severity if violation
}

// SeverityLevel represents the severity of a motion violation
type SeverityLevel string

const (
	SeverityLow      SeverityLevel = "low"
	SeverityMedium   SeverityLevel = "medium"
	SeverityHigh     SeverityLevel = "high"
	SeverityCritical SeverityLevel = "critical"
)

// MotionDetectionResult represents a detected motion pattern
type MotionDetectionResult struct {
	PatternName    string        `json:"patternName"`
	Pattern        MotionPattern `json:"pattern"`
	StartTimeMs    int64         `json:"startTimeMs"`
	EndTimeMs      int64         `json:"endTimeMs"`
	Confidence     float64       `json:"confidence"` // 0.0 - 1.0
	MatchScore     float64       `json:"matchScore"` // 0.0 - 1.0
	PeakAccelX     float64       `json:"peakAccelX"`
	PeakAccelY     float64       `json:"peakAccelY"`
	PeakAccelZ     float64       `json:"peakAccelZ"`
	PeakAngularVel float64       `json:"peakAngularVel"`
	Severity       SeverityLevel `json:"severity"`
	IsViolation    bool          `json:"isViolation"`
}

// MotionRule represents a rule for determining violations
type MotionRule struct {
	Name                string        `json:"name"`
	Description         string        `json:"description"`
	AllowedPatterns     []string      `json:"allowedPatterns"`
	ForbiddenPatterns   []string      `json:"forbiddenPatterns"`
	MinConfidence       float64       `json:"minConfidence"` // 0.0 - 1.0
	MaxViolations       int           `json:"maxViolations"`
	ViolationResetMs    int           `json:"violationResetMs"`  // milliseconds
	ConsequenceAction   string        `json:"consequenceAction"` // Action to take
	ConsequenceSeverity SeverityLevel `json:"consequenceSeverity"`
	Enabled             bool          `json:"enabled"`
}

// MotionState represents the current motion state
type MotionState string

const (
	StateUnknown         MotionState = "unknown"
	StateCalibrating     MotionState = "calibrating"
	StateIdle            MotionState = "idle"
	StateMoving          MotionState = "moving"
	StateViolation       MotionState = "violation"
	StatePatternDetected MotionState = "pattern_detected"
	StateError           MotionState = "error"
)

// CalibrationData holds sensor calibration data
type CalibrationData struct {
	GravityVectorX    float64 `json:"gravityVectorX"`
	GravityVectorY    float64 `json:"gravityVectorY"`
	GravityVectorZ    float64 `json:"gravityVectorZ"`
	ZeroAccelerationX float64 `json:"zeroAccelerationX"`
	ZeroAccelerationY float64 `json:"zeroAccelerationY"`
	ZeroAccelerationZ float64 `json:"zeroAccelerationZ"`
	ZeroAngularVelX   float64 `json:"zeroAngularVelX"`
	ZeroAngularVelY   float64 `json:"zeroAngularVelY"`
	ZeroAngularVelZ   float64 `json:"zeroAngularVelZ"`
	NoiseThreshold    float64 `json:"noiseThreshold"`
	Sensitivity       float64 `json:"sensitivity"`
	Calibrated        bool    `json:"calibrated"`
}

// MotionStats holds motion statistics
type MotionStats struct {
	TotalSamples         int            `json:"totalSamples"`
	ViolationsDetected   int            `json:"violationsDetected"`
	PatternsMatched      int            `json:"patternsMatched"`
	AverageConfidence    float64        `json:"averageConfidence"`
	MaxConfidence        float64        `json:"maxConfidence"`
	MinConfidence        float64        `json:"minConfidence"`
	PatternCounts        map[string]int `json:"patternCounts"`
	FirstDetectionTimeMs int64          `json:"firstDetectionTimeMs"`
	LastDetectionTimeMs  int64          `json:"lastDetectionTimeMs"`
}

// =============================================================================
// Configuration
// =============================================================================

// MotionConfig holds configuration for the MotionJudgeAgent
type MotionConfig struct {
	// Detection settings
	SamplingRateHz      float64 `json:"samplingRateHz"`      // Sampling rate
	WindowSizeMs        int     `json:"windowSizeMs"`        // Analysis window size
	StepSizeMs          int     `json:"stepSizeMs"`          // Step size for sliding window
	MinMatchScore       float64 `json:"minMatchScore"`       // Minimum match score
	ConfidenceThreshold float64 `json:"confidenceThreshold"` // Minimum confidence

	// Calibration
	AutoCalibrate         bool    `json:"autoCalibrate"`
	CalibrationDurationMs int     `json:"calibrationDurationMs"`
	CalibrationThreshold  float64 `json:"calibrationThreshold"`

	// Sensitivity
	AccelerationSensitivity float64 `json:"accelerationSensitivity"`
	AngularSensitivity      float64 `json:"angularSensitivity"`
	OrientationSensitivity  float64 `json:"orientationSensitivity"`

	// Thresholds
	MotionThreshold    float64 `json:"motionThreshold"`
	VibrationThreshold float64 `json:"vibrationThreshold"`
	ImpactThreshold    float64 `json:"impactThreshold"`

	// Filtering
	EnableLowPassFilter  bool    `json:"enableLowPassFilter"`
	LowPassCutoffHz      float64 `json:"lowPassCutoffHz"`
	EnableHighPassFilter bool    `json:"enableHighPassFilter"`
	HighPassCutoffHz     float64 `json:"highPassCutoffHz"`

	// Logging
	LogAllDetections  bool `json:"logAllDetections"`
	LogViolationsOnly bool `json:"logViolationsOnly"`
}

// DefaultMotionConfig returns a default configuration
func DefaultMotionConfig() MotionConfig {
	return MotionConfig{
		SamplingRateHz:          100.0,
		WindowSizeMs:            100,
		StepSizeMs:              50,
		MinMatchScore:           0.6,
		ConfidenceThreshold:     0.7,
		AutoCalibrate:           true,
		CalibrationDurationMs:   5000,
		CalibrationThreshold:    0.01,
		AccelerationSensitivity: 1.0,
		AngularSensitivity:      1.0,
		OrientationSensitivity:  1.0,
		MotionThreshold:         0.5,
		VibrationThreshold:      0.1,
		ImpactThreshold:         2.0,
		EnableLowPassFilter:     true,
		LowPassCutoffHz:         5.0,
		EnableHighPassFilter:    true,
		HighPassCutoffHz:        0.1,
		LogAllDetections:        false,
		LogViolationsOnly:       true,
	}
}

// =============================================================================
// Motion Judge Agent
// =============================================================================

// MotionJudgeAgent detects motion patterns and identifies violations
type MotionJudgeAgent struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config MotionConfig

	// Hardware callbacks
	getMotionDataFunc func() (MotionData, error)

	// Calibration
	calibration        CalibrationData
	calibrationSamples []MotionData
	calibrating        bool
	// calibrationCancel stops the pending calibration timer goroutine. It is
	// created per calibration run and closed by cancelCalibrationLocked.
	// Without it the timer goroutine outlives Stop(), then wakes and mutates
	// a stopped agent and emits on a bus it is no longer registered with.
	calibrationCancel chan struct{}
	// monitorCancel stops the monitor loop. Without it monitor() ticks
	// forever: it outlives Stop() and keeps polling the motion sensor on a
	// stopped agent.
	monitorCancel chan struct{}

	// State
	state           MotionState
	detectionActive bool

	// Data
	dataWindow []MotionData

	// Patterns and Rules
	patterns map[string]MotionPattern
	rules    map[string]MotionRule

	// Detection results
	recentDetections []MotionDetectionResult
	lastDetection    MotionDetectionResult

	// Statistics
	stats MotionStats

	// Violation tracking
	violationCount      int
	lastViolationTimeMs int64

	// Context
	currentGameId    string
	currentSessionId string
}

// NewMotionJudgeAgent creates a new MotionJudgeAgent
func NewMotionJudgeAgent() *MotionJudgeAgent {
	agent := &MotionJudgeAgent{
		BaseAgent: core.NewBaseAgent(
			"motion_judge",
			"Motion Judge",
			"Detects motion patterns and identifies rule violations",
		),
		config:           DefaultMotionConfig(),
		detectionActive:  false,
		calibrating:      false,
		dataWindow:       make([]MotionData, 0),
		patterns:         make(map[string]MotionPattern),
		rules:            make(map[string]MotionRule),
		recentDetections: make([]MotionDetectionResult, 0),
		stats:            MotionStats{PatternCounts: make(map[string]int)},
	}

	// Set agent properties
	config := agent.GetConfig()
	config.Priority = core.AgentPriorityHigh
	config.Enabled = true
	config.AutoStart = true
	agent.SetConfig(config)

	// Initialize patterns and rules
	agent.initializePatterns()
	agent.initializeRules()

	return agent
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (a *MotionJudgeAgent) Initialize(config core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(config); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.state = StateUnknown
	a.detectionActive = false
	a.calibrating = false
	a.dataWindow = make([]MotionData, 0)
	a.recentDetections = make([]MotionDetectionResult, 0)
	a.stats = MotionStats{PatternCounts: make(map[string]int)}
	a.violationCount = 0

	// Set up message handlers
	a.setupMessageHandlers()

	a.LogInfo("MotionJudgeAgent initialized")
	return nil
}

// Start starts the agent
func (a *MotionJudgeAgent) Start() error {
	if err := a.BaseAgent.Start(); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	// Auto-calibrate if needed
	if a.config.AutoCalibrate && !a.calibration.Calibrated {
		if err := a.startCalibrationLocked(); err != nil {
			a.LogError(fmt.Sprintf("Failed to start calibration: %v", err))
			return err
		}
	}

	// Start detection
	a.detectionActive = true
	a.state = StateIdle

	// Start monitoring loop. a.mu is already held by this function, so the
	// locked helper is used directly — re-locking here would deadlock.
	a.cancelMonitorLocked()
	monitorCancel := make(chan struct{})
	a.monitorCancel = monitorCancel

	go a.monitor(monitorCancel)

	a.LogInfo("MotionJudgeAgent started - motion detection active")
	return nil
}

// Stop stops the agent
func (a *MotionJudgeAgent) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Stop the calibration timer before anything else: it must not wake up
	// after the agent has been unregistered from the bus.
	a.cancelCalibrationLocked()
	a.cancelMonitorLocked()
	a.calibrating = false

	a.detectionActive = false
	a.state = StateUnknown
	a.dataWindow = make([]MotionData, 0)

	return a.BaseAgent.Stop()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (a *MotionJudgeAgent) SetConfig(config core.AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.BaseAgent.SetConfig(config)
}

// SetMotionConfig sets the motion-specific configuration
func (a *MotionJudgeAgent) SetMotionConfig(config MotionConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.config = config
	a.LogInfo("Motion configuration updated")
}

// =============================================================================
// Hardware Integration
// =============================================================================

// SetMotionDataCallback sets the callback for getting motion data
func (a *MotionJudgeAgent) SetMotionDataCallback(callback func() (MotionData, error)) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.getMotionDataFunc = callback
	a.LogInfo("Motion data callback set")
}

// ProcessMotionData processes new motion data
func (a *MotionJudgeAgent) ProcessMotionData(data MotionData) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.detectionActive {
		return
	}

	// Process the data
	a.processSensorDataLocked(data)

	// Detect patterns
	if len(a.dataWindow) >= a.getWindowSize() {
		results := a.detectPatternsLocked()
		for _, result := range results {
			a.onPatternDetectedLocked(result)
		}

		// Check for violations
		violations := a.checkViolationsLocked()
		for _, violation := range violations {
			a.onViolationDetectedLocked(violation)
		}
	}
}

// =============================================================================
// Detection
// =============================================================================

// detectPatterns detects motion patterns in the current window
func (a *MotionJudgeAgent) detectPatterns() []MotionDetectionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.detectPatternsLocked()
}

// detectPatternsLocked is detectPatterns with the lock already held.
//
// ProcessMotionData holds a.mu for the whole of its work and called these
// five directly; each locked a.mu again, and sync.RWMutex is not reentrant.
// The motion judge therefore hung on the very first sample it was given,
// while holding the write lock, which wedged the whole agent.
func (a *MotionJudgeAgent) detectPatternsLocked() []MotionDetectionResult {

	var results []MotionDetectionResult

	if len(a.dataWindow) == 0 {
		return results
	}

	// Extract features from the window
	features := a.extractFeatures(a.dataWindow)

	// Match features against all patterns
	matchScores := a.matchPatterns(features)

	// Filter matches by threshold
	for patternName, score := range matchScores {
		if score >= a.config.MinMatchScore {
			pattern := a.patterns[patternName]

			result := MotionDetectionResult{
				PatternName: pattern.Name,
				Pattern:     pattern,
				StartTimeMs: a.dataWindow[0].TimestampMs,
				EndTimeMs:   a.dataWindow[len(a.dataWindow)-1].TimestampMs,
				MatchScore:  score,
				Confidence:  a.calculateConfidence(pattern, score),
				IsViolation: pattern.IsViolation,
				Severity:    pattern.ViolationSeverity,
			}

			// Find peak values
			for _, data := range a.dataWindow {
				accel := math.Sqrt(data.AccelerationX*data.AccelerationX + data.AccelerationY*data.AccelerationY + data.AccelerationZ*data.AccelerationZ)
				if accel > result.PeakAccelX {
					result.PeakAccelX = accel
				}

				angular := math.Sqrt(data.AngularVelX*data.AngularVelX + data.AngularVelY*data.AngularVelY + data.AngularVelZ*data.AngularVelZ)
				if angular > result.PeakAngularVel {
					result.PeakAngularVel = angular
				}
			}

			// Update statistics
			a.stats.PatternsMatched++
			a.stats.PatternCounts[patternName]++
			a.stats.AverageConfidence = (a.stats.AverageConfidence*float64(a.stats.PatternsMatched-1) + result.Confidence) / float64(a.stats.PatternsMatched)
			if result.Confidence > a.stats.MaxConfidence {
				a.stats.MaxConfidence = result.Confidence
			}
			if a.stats.MinConfidence == 0 || result.Confidence < a.stats.MinConfidence {
				a.stats.MinConfidence = result.Confidence
			}

			if a.stats.FirstDetectionTimeMs == 0 {
				a.stats.FirstDetectionTimeMs = result.StartTimeMs
			}
			a.stats.LastDetectionTimeMs = result.EndTimeMs

			results = append(results, result)
		}
	}

	// Keep recent detections
	if len(results) > 0 {
		a.lastDetection = results[0]
		a.recentDetections = append(a.recentDetections, results...)
		if len(a.recentDetections) > 10 {
			a.recentDetections = a.recentDetections[1:]
		}
	}

	return results
}

// checkViolations checks for rule violations
func (a *MotionJudgeAgent) checkViolations() []MotionDetectionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.checkViolationsLocked()
}

// checkViolationsLocked is checkViolations with the lock already held.
//
// ProcessMotionData holds a.mu for the whole of its work and called these
// five directly; each locked a.mu again, and sync.RWMutex is not reentrant.
// The motion judge therefore hung on the very first sample it was given,
// while holding the write lock, which wedged the whole agent.
func (a *MotionJudgeAgent) checkViolationsLocked() []MotionDetectionResult {

	// Detect all patterns first
	detectedPatterns := a.detectPatternsLocked()

	var violations []MotionDetectionResult

	// Check rules against detected patterns
	for _, rule := range a.rules {
		if !rule.Enabled {
			continue
		}

		// Check forbidden patterns
		for _, pattern := range detectedPatterns {
			for _, forbidden := range rule.ForbiddenPatterns {
				if pattern.PatternName == forbidden {
					if pattern.Confidence >= rule.MinConfidence {
						violation := pattern
						violation.IsViolation = true
						violation.Severity = rule.ConsequenceSeverity
						violations = append(violations, violation)
					}
				}
			}
		}
	}

	// Also check simple threshold violations
	if len(a.dataWindow) > 0 {
		peakData := a.dataWindow[0]
		for _, data := range a.dataWindow {
			accel := math.Sqrt(data.AccelerationX*data.AccelerationX + data.AccelerationY*data.AccelerationY + data.AccelerationZ*data.AccelerationZ)
			if accel > peakData.AccelerationX {
				peakData = data
			}
		}

		// Check impact threshold
		accel := math.Sqrt(peakData.AccelerationX*peakData.AccelerationX + peakData.AccelerationY*peakData.AccelerationY + peakData.AccelerationZ*peakData.AccelerationZ)
		if accel > a.config.ImpactThreshold {
			violation := MotionDetectionResult{
				PatternName: "impact",
				StartTimeMs: a.dataWindow[0].TimestampMs,
				EndTimeMs:   a.dataWindow[len(a.dataWindow)-1].TimestampMs,
				Confidence:  1.0,
				MatchScore:  1.0,
				PeakAccelX:  peakData.AccelerationX,
				PeakAccelY:  peakData.AccelerationY,
				PeakAccelZ:  peakData.AccelerationZ,
				IsViolation: true,
				Severity:    SeverityHigh,
			}
			violations = append(violations, violation)
		}
	}

	return violations
}

// =============================================================================
// Calibration
// =============================================================================

// StartCalibration starts the calibration process
func (a *MotionJudgeAgent) StartCalibration() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.startCalibrationLocked()
}

// startCalibrationLocked performs calibration startup. The caller MUST already
// hold a.mu. sync.RWMutex is not reentrant, so a locked caller (such as Start)
// must use this instead of StartCalibration or it will deadlock itself.
func (a *MotionJudgeAgent) startCalibrationLocked() error {
	if a.state == StateCalibrating {
		return fmt.Errorf("already calibrating")
	}

	// Cancel any timer left over from a previous run, or they stack up.
	a.cancelCalibrationLocked()

	a.calibration = CalibrationData{}
	a.calibrationSamples = make([]MotionData, 0)
	a.calibrating = true
	a.state = StateCalibrating

	a.LogInfo("Calibration started")

	// Start calibration timer. The cancel channel is captured by value so a
	// later run cannot close this goroutine's channel twice.
	cancel := make(chan struct{})
	a.calibrationCancel = cancel
	duration := time.Duration(a.config.CalibrationDurationMs) * time.Millisecond

	go func() {
		timer := time.NewTimer(duration)
		defer timer.Stop()

		select {
		case <-timer.C:
			if err := a.StopCalibration(); err != nil {
				a.LogError(fmt.Sprintf("Calibration failed: %v", err))
			}
		case <-cancel:
			// The agent stopped, or calibration was ended another way.
		}
	}()

	return nil
}

// cancelCalibrationLocked stops the pending calibration timer goroutine, if
// any. The caller MUST already hold a.mu.
func (a *MotionJudgeAgent) cancelCalibrationLocked() {
	if a.calibrationCancel != nil {
		close(a.calibrationCancel)
		a.calibrationCancel = nil
	}
}

// StopCalibration stops the calibration and computes calibration data
func (a *MotionJudgeAgent) StopCalibration() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.calibrating {
		return fmt.Errorf("not calibrating")
	}

	// Whether this came from the timer or from a caller, no timer should
	// remain pending afterwards.
	a.cancelCalibrationLocked()

	// Calculate calibration data
	if len(a.calibrationSamples) > 0 {
		// Calculate average gravity vector
		var sumX, sumY, sumZ float64
		for _, sample := range a.calibrationSamples {
			sumX += sample.AccelerationX
			sumY += sample.AccelerationY
			sumZ += sample.AccelerationZ
		}
		a.calibration.GravityVectorX = sumX / float64(len(a.calibrationSamples))
		a.calibration.GravityVectorY = sumY / float64(len(a.calibrationSamples))
		a.calibration.GravityVectorZ = sumZ / float64(len(a.calibrationSamples))

		// Set zero offsets
		a.calibration.ZeroAccelerationX = a.calibration.GravityVectorX
		a.calibration.ZeroAccelerationY = a.calibration.GravityVectorY
		a.calibration.ZeroAccelerationZ = a.calibration.GravityVectorZ

		// Calculate noise threshold
		var maxNoise float64
		for _, sample := range a.calibrationSamples {
			noise := math.Sqrt(
				math.Pow(sample.AccelerationX-a.calibration.GravityVectorX, 2) +
					math.Pow(sample.AccelerationY-a.calibration.GravityVectorY, 2) +
					math.Pow(sample.AccelerationZ-a.calibration.GravityVectorZ, 2),
			)
			if noise > maxNoise {
				maxNoise = noise
			}
		}
		a.calibration.NoiseThreshold = maxNoise * 1.5

		a.calibration.Calibrated = true

		// Reset calibration state
		a.calibrationSamples = make([]MotionData, 0)
		a.calibrating = false

		// Update state
		if a.detectionActive {
			a.state = StateIdle
		} else {
			a.state = StateUnknown
		}

		a.LogInfo("Calibration completed")

		// Emit calibration complete event
		a.emitCalibrationComplete()
	}

	return nil
}

// IsCalibrated returns true if calibration is complete
func (a *MotionJudgeAgent) IsCalibrated() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.calibration.Calibrated
}

// =============================================================================
// Pattern and Rule Management
// =============================================================================

func (a *MotionJudgeAgent) initializePatterns() {
	// Hip thrust pattern
	a.patterns["hip_thrust"] = MotionPattern{
		Name:              "hip_thrust",
		Description:       "Forward thrusting motion of the hips",
		MatchThreshold:    0.7,
		MinDurationMs:     200,
		MaxDurationMs:     2000,
		Weight:            1.0,
		Enabled:           true,
		IsViolation:       true,
		ViolationSeverity: SeverityMedium,
	}

	// Pelvic rotation pattern
	a.patterns["pelvic_rotation"] = MotionPattern{
		Name:              "pelvic_rotation",
		Description:       "Circular motion of the pelvis",
		MatchThreshold:    0.7,
		MinDurationMs:     300,
		MaxDurationMs:     3000,
		Weight:            1.0,
		Enabled:           true,
		IsViolation:       true,
		ViolationSeverity: SeverityMedium,
	}

	// Rapid shaking pattern
	a.patterns["shaking"] = MotionPattern{
		Name:              "shaking",
		Description:       "Rapid back-and-forth motion",
		MatchThreshold:    0.8,
		MinDurationMs:     100,
		MaxDurationMs:     1000,
		Weight:            0.8,
		Enabled:           true,
		IsViolation:       true,
		ViolationSeverity: SeverityHigh,
	}

	// Impact pattern
	a.patterns["impact"] = MotionPattern{
		Name:              "impact",
		Description:       "Sudden impact or hit",
		MatchThreshold:    0.9,
		MinDurationMs:     50,
		MaxDurationMs:     500,
		Weight:            0.5,
		Enabled:           true,
		IsViolation:       true,
		ViolationSeverity: SeverityCritical,
	}

	a.LogInfo(fmt.Sprintf("Initialized %d motion patterns", len(a.patterns)))
}

func (a *MotionJudgeAgent) initializeRules() {
	// Strict rule: no movement during denial
	a.rules["strict_no_movement"] = MotionRule{
		Name:                "strict_no_movement",
		Description:         "No movement allowed during denial phase",
		ForbiddenPatterns:   []string{"hip_thrust", "pelvic_rotation", "shaking", "impact"},
		MinConfidence:       0.5,
		MaxViolations:       3,
		ViolationResetMs:    10000,
		ConsequenceAction:   "tens_shock",
		ConsequenceSeverity: SeverityHigh,
		Enabled:             true,
	}

	// Lenient rule: only major movements are violations
	a.rules["lenient_movement"] = MotionRule{
		Name:                "lenient_movement",
		Description:         "Only major movements count as violations",
		ForbiddenPatterns:   []string{"impact"},
		MinConfidence:       0.7,
		MaxViolations:       5,
		ViolationResetMs:    15000,
		ConsequenceAction:   "intensity_increase",
		ConsequenceSeverity: SeverityMedium,
		Enabled:             true,
	}

	a.LogInfo(fmt.Sprintf("Initialized %d motion rules", len(a.rules)))
}

// AddPattern adds a motion pattern
func (a *MotionJudgeAgent) AddPattern(pattern MotionPattern) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.patterns[pattern.Name] = pattern
	a.LogInfo(fmt.Sprintf("Pattern added: %s", pattern.Name))
}

// RemovePattern removes a motion pattern
func (a *MotionJudgeAgent) RemovePattern(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.patterns, name)
	a.LogInfo(fmt.Sprintf("Pattern removed: %s", name))
}

// AddRule adds a motion rule
func (a *MotionJudgeAgent) AddRule(rule MotionRule) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.rules[rule.Name] = rule
	a.LogInfo(fmt.Sprintf("Rule added: %s", rule.Name))
}

// RemoveRule removes a motion rule
func (a *MotionJudgeAgent) RemoveRule(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.rules, name)
	a.LogInfo(fmt.Sprintf("Rule removed: %s", name))
}

// =============================================================================
// State Accessors
// =============================================================================

// GetState returns the current agent state
func (a *MotionJudgeAgent) GetState() core.AgentState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// Convert MotionState to AgentState
	switch a.state {
	case StateIdle:
		return core.StateRunning
	case StateMoving, StateViolation, StatePatternDetected:
		return core.StateRunning
	case StateCalibrating:
		return core.StateStarting
	case StateError:
		return core.StateError
	default:
		return core.StateInitialized
	}
}

// GetLastDetection returns the last detection result
func (a *MotionJudgeAgent) GetLastDetection() MotionDetectionResult {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.lastDetection
}

// GetViolationCount returns the number of violations detected
func (a *MotionJudgeAgent) GetViolationCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.violationCount
}

// ResetViolationCount resets the violation count
func (a *MotionJudgeAgent) ResetViolationCount() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.violationCount = 0
	a.lastViolationTimeMs = 0
	a.LogInfo("Violation count reset")
}

// GetStats returns motion statistics
func (a *MotionJudgeAgent) GetStats() MotionStats {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.stats
}

// =============================================================================
// Internal Methods
// =============================================================================

func (a *MotionJudgeAgent) getWindowSize() int {
	return int(a.config.SamplingRateHz * (float64(a.config.WindowSizeMs) / 1000.0))
}

func (a *MotionJudgeAgent) monitor(cancel <-chan struct{}) {
	a.mu.RLock()
	stepMs := a.config.StepSizeMs
	a.mu.RUnlock()

	ticker := time.NewTicker(time.Duration(stepMs) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-cancel:
			return
		case <-ticker.C:
			// detectionActive and getMotionDataFunc are written by Stop and
			// SetConfig on other goroutines; read them under the lock.
			a.mu.RLock()
			active := a.detectionActive
			getData := a.getMotionDataFunc
			a.mu.RUnlock()

			if active && getData != nil {
				data, err := getData()
				if err == nil {
					a.ProcessMotionData(data)
				}
			}
		}
	}
}

// cancelMonitorLocked stops the monitor loop, if any. The caller MUST already
// hold a.mu.
func (a *MotionJudgeAgent) cancelMonitorLocked() {
	if a.monitorCancel != nil {
		close(a.monitorCancel)
		a.monitorCancel = nil
	}
}

func (a *MotionJudgeAgent) processSensorData(data MotionData) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.processSensorDataLocked(data)
}

// processSensorDataLocked is processSensorData with the lock already held.
//
// ProcessMotionData holds a.mu for the whole of its work and called these
// five directly; each locked a.mu again, and sync.RWMutex is not reentrant.
// The motion judge therefore hung on the very first sample it was given,
// while holding the write lock, which wedged the whole agent.
func (a *MotionJudgeAgent) processSensorDataLocked(data MotionData) {

	// Filter and normalize data
	processed := a.filterData(data)
	processed = a.normalizeData(processed)

	// Add to window
	a.dataWindow = append(a.dataWindow, processed)

	// Limit window size
	windowSize := a.getWindowSize()
	if len(a.dataWindow) > windowSize {
		a.dataWindow = a.dataWindow[len(a.dataWindow)-windowSize:]
	}

	// Update statistics
	a.stats.TotalSamples++

	// If calibrating, collect samples
	if a.calibrating {
		a.calibrationSamples = append(a.calibrationSamples, data)
	}

	// Update state
	a.updateState()
}

func (a *MotionJudgeAgent) filterData(data MotionData) MotionData {
	// Apply low-pass filter if enabled
	if a.config.EnableLowPassFilter && len(a.dataWindow) > 0 {
		last := a.dataWindow[len(a.dataWindow)-1]
		alpha := 0.1 // Smoothing factor

		filtered := data
		filtered.AccelerationX = last.AccelerationX*(1-alpha) + data.AccelerationX*alpha
		filtered.AccelerationY = last.AccelerationY*(1-alpha) + data.AccelerationY*alpha
		filtered.AccelerationZ = last.AccelerationZ*(1-alpha) + data.AccelerationZ*alpha
		filtered.AngularVelX = last.AngularVelX*(1-alpha) + data.AngularVelX*alpha
		filtered.AngularVelY = last.AngularVelY*(1-alpha) + data.AngularVelY*alpha
		filtered.AngularVelZ = last.AngularVelZ*(1-alpha) + data.AngularVelZ*alpha

		return filtered
	}

	return data
}

func (a *MotionJudgeAgent) normalizeData(data MotionData) MotionData {
	normalized := data

	// Subtract calibration offsets
	normalized.AccelerationX -= a.calibration.ZeroAccelerationX
	normalized.AccelerationY -= a.calibration.ZeroAccelerationY
	normalized.AccelerationZ -= a.calibration.ZeroAccelerationZ
	normalized.AngularVelX -= a.calibration.ZeroAngularVelX
	normalized.AngularVelY -= a.calibration.ZeroAngularVelY
	normalized.AngularVelZ -= a.calibration.ZeroAngularVelZ

	// Apply sensitivity multipliers
	normalized.AccelerationX *= a.config.AccelerationSensitivity
	normalized.AccelerationY *= a.config.AccelerationSensitivity
	normalized.AccelerationZ *= a.config.AccelerationSensitivity
	normalized.AngularVelX *= a.config.AngularSensitivity
	normalized.AngularVelY *= a.config.AngularSensitivity
	normalized.AngularVelZ *= a.config.AngularSensitivity

	return normalized
}

func (a *MotionJudgeAgent) extractFeatures(window []MotionData) []float64 {
	if len(window) == 0 {
		return []float64{}
	}

	// Calculate basic statistical features
	var meanAccelX, meanAccelY, meanAccelZ float64
	var meanVelX, meanVelY, meanVelZ float64
	var minAccelX, maxAccelX float64 = math.MaxFloat64, -math.MaxFloat64
	var minAccelY, maxAccelY float64 = math.MaxFloat64, -math.MaxFloat64
	var minAccelZ, maxAccelZ float64 = math.MaxFloat64, -math.MaxFloat64

	// Calculate means
	for _, data := range window {
		meanAccelX += data.AccelerationX
		meanAccelY += data.AccelerationY
		meanAccelZ += data.AccelerationZ
		meanVelX += data.AngularVelX
		meanVelY += data.AngularVelY
		meanVelZ += data.AngularVelZ

		if data.AccelerationX < minAccelX {
			minAccelX = data.AccelerationX
		}
		if data.AccelerationX > maxAccelX {
			maxAccelX = data.AccelerationX
		}
		if data.AccelerationY < minAccelY {
			minAccelY = data.AccelerationY
		}
		if data.AccelerationY > maxAccelY {
			maxAccelY = data.AccelerationY
		}
		if data.AccelerationZ < minAccelZ {
			minAccelZ = data.AccelerationZ
		}
		if data.AccelerationZ > maxAccelZ {
			maxAccelZ = data.AccelerationZ
		}
	}

	meanAccelX /= float64(len(window))
	meanAccelY /= float64(len(window))
	meanAccelZ /= float64(len(window))
	meanVelX /= float64(len(window))
	meanVelY /= float64(len(window))
	meanVelZ /= float64(len(window))

	// Calculate standard deviations
	var stdAccelX, stdAccelY, stdAccelZ float64
	var stdVelX, stdVelY, stdVelZ float64

	for _, data := range window {
		stdAccelX += math.Pow(data.AccelerationX-meanAccelX, 2)
		stdAccelY += math.Pow(data.AccelerationY-meanAccelY, 2)
		stdAccelZ += math.Pow(data.AccelerationZ-meanAccelZ, 2)
		stdVelX += math.Pow(data.AngularVelX-meanVelX, 2)
		stdVelY += math.Pow(data.AngularVelY-meanVelY, 2)
		stdVelZ += math.Pow(data.AngularVelZ-meanVelZ, 2)
	}

	stdAccelX = math.Sqrt(stdAccelX / float64(len(window)))
	stdAccelY = math.Sqrt(stdAccelY / float64(len(window)))
	stdAccelZ = math.Sqrt(stdAccelZ / float64(len(window)))
	stdVelX = math.Sqrt(stdVelX / float64(len(window)))
	stdVelY = math.Sqrt(stdVelY / float64(len(window)))
	stdVelZ = math.Sqrt(stdVelZ / float64(len(window)))

	// Feature vector
	features := []float64{
		meanAccelX, meanAccelY, meanAccelZ,
		stdAccelX, stdAccelY, stdAccelZ,
		meanVelX, meanVelY, meanVelZ,
		stdVelX, stdVelY, stdVelZ,
		minAccelX, maxAccelX,
		minAccelY, maxAccelY,
		minAccelZ, maxAccelZ,
	}

	return features
}

func (a *MotionJudgeAgent) matchPatterns(features []float64) map[string]float64 {
	matchScores := make(map[string]float64)

	for name, pattern := range a.patterns {
		if !pattern.Enabled {
			continue
		}

		// Simple similarity matching
		// In a real implementation, use a proper ML model
		featureMagnitude := 0.0
		for _, f := range features {
			featureMagnitude += math.Abs(f)
		}
		featureMagnitude /= float64(len(features))

		// Simple heuristic
		score := featureMagnitude * pattern.Weight
		score = math.Min(1.0, math.Max(0.0, score))

		matchScores[name] = score
	}

	return matchScores
}

func (a *MotionJudgeAgent) calculateConfidence(pattern MotionPattern, matchScore float64) float64 {
	confidence := matchScore * pattern.Weight
	confidence = math.Min(1.0, math.Max(0.0, confidence))
	return confidence
}

func (a *MotionJudgeAgent) updateState() {
	if a.state == StateCalibrating {
		return
	}

	if !a.detectionActive {
		a.state = StateUnknown
		return
	}

	if len(a.dataWindow) == 0 {
		a.state = StateIdle
		return
	}

	// Calculate average motion magnitude
	totalMotion := 0.0
	for _, data := range a.dataWindow {
		accel := math.Sqrt(data.AccelerationX*data.AccelerationX + data.AccelerationY*data.AccelerationY + data.AccelerationZ*data.AccelerationZ)
		angular := math.Sqrt(data.AngularVelX*data.AngularVelX + data.AngularVelY*data.AngularVelY + data.AngularVelZ*data.AngularVelZ)
		totalMotion += accel + angular
	}
	avgMotion := totalMotion / float64(len(a.dataWindow))

	if avgMotion > a.config.MotionThreshold*2 {
		a.state = StateMoving
	} else if avgMotion > a.config.MotionThreshold {
		a.state = StateMoving
	} else {
		a.state = StateIdle
	}
}

// =============================================================================
// Event Handlers
// =============================================================================

func (a *MotionJudgeAgent) setupMessageHandlers() {
	// Handle motion data
	a.OnMessage(core.MessageMotionData, func(msg *core.AgentMessage) {
		var data MotionData
		if err := msg.GetPayload(&data); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse motion data: %v", err))
			return
		}

		a.ProcessMotionData(data)
	})

	// Handle game events
	a.OnMessage(core.MessageGameStarted, func(msg *core.AgentMessage) {
		var data struct {
			GameID    string `json:"gameId"`
			SessionID string `json:"sessionId"`
		}
		if err := msg.GetPayload(&data); err == nil {
			a.currentGameId = data.GameID
			a.currentSessionId = data.SessionID
			a.ResetViolationCount()
		}
	})

	a.OnMessage(core.MessageGameEnded, func(msg *core.AgentMessage) {
		a.ResetViolationCount()
	})

	a.OnMessage(core.MessageGamePaused, func(msg *core.AgentMessage) {
		// Continue detection but don't report violations
	})

	a.OnMessage(core.MessageGameResumed, func(msg *core.AgentMessage) {
		// Resume normal operation
	})

	// Handle ping
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, a.GetID())
		a.SendMessage(pong)
	})
}

func (a *MotionJudgeAgent) onPatternDetected(result MotionDetectionResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onPatternDetectedLocked(result)
}

// onPatternDetectedLocked is onPatternDetected with the lock already held.
//
// ProcessMotionData holds a.mu for the whole of its work and called these
// five directly; each locked a.mu again, and sync.RWMutex is not reentrant.
// The motion judge therefore hung on the very first sample it was given,
// while holding the write lock, which wedged the whole agent.
func (a *MotionJudgeAgent) onPatternDetectedLocked(result MotionDetectionResult) {

	// Log detection
	if a.config.LogAllDetections || (a.config.LogViolationsOnly && result.IsViolation) {
		a.LogInfo(fmt.Sprintf("Pattern detected: %s (confidence: %.2f)", result.PatternName, result.Confidence))
	}

	// Store detection
	a.lastDetection = result
	a.recentDetections = append(a.recentDetections, result)
	if len(a.recentDetections) > 10 {
		a.recentDetections = a.recentDetections[1:]
	}

	// Emit pattern detected event
	a.emitPatternDetected(result)

	// If it's a violation, handle it
	if result.IsViolation {
		a.onViolationDetected(result)
	}
}

func (a *MotionJudgeAgent) onViolationDetected(result MotionDetectionResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onViolationDetectedLocked(result)
}

// onViolationDetectedLocked is onViolationDetected with the lock already held.
//
// ProcessMotionData holds a.mu for the whole of its work and called these
// five directly; each locked a.mu again, and sync.RWMutex is not reentrant.
// The motion judge therefore hung on the very first sample it was given,
// while holding the write lock, which wedged the whole agent.
func (a *MotionJudgeAgent) onViolationDetectedLocked(result MotionDetectionResult) {

	a.violationCount++
	a.lastViolationTimeMs = result.EndTimeMs
	a.stats.ViolationsDetected++

	// Determine severity
	severity := a.determineSeverity(result)

	// Update state
	a.state = StateViolation

	// Log violation
	a.LogWarning(fmt.Sprintf("Motion violation: %s (severity: %s, count: %d)",
		result.PatternName, severity, a.violationCount))

	// Emit violation event. The ConsequenceDirector subscribes to this and
	// triggers the punishment from it.
	//
	// This used to be followed by sendToConsequenceDirector, which sent a
	// MessageConsequenceRequest for the SAME violation, addressed to
	// "consequence_director" at PriorityHigh. The director has no handler
	// for that type, so it was dropped — and wiring one up would have
	// punished every violation twice. One violation, one request.
	a.emitViolationDetected(result, severity)
}

func (a *MotionJudgeAgent) determineSeverity(result MotionDetectionResult) SeverityLevel {
	// Use pattern's severity if set
	if result.Severity != "" {
		return result.Severity
	}

	// Determine based on confidence and match score
	avgScore := (result.Confidence + result.MatchScore) / 2.0

	if avgScore >= 0.8 {
		return SeverityCritical
	} else if avgScore >= 0.6 {
		return SeverityHigh
	} else if avgScore >= 0.4 {
		return SeverityMedium
	}

	return SeverityLow
}

// =============================================================================
// Event Emission
// =============================================================================

func (a *MotionJudgeAgent) emitPatternDetected(result MotionDetectionResult) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("motion_pattern_detected", a.GetID()).
		WithPayload(result)

	a.GetMessageBus().Broadcast(msg)
}

func (a *MotionJudgeAgent) emitViolationDetected(result MotionDetectionResult, severity SeverityLevel) {
	if a.GetMessageBus() == nil {
		return
	}

	// FIELD NAMES ARE A CONTRACT. The ConsequenceDirector's handler for this
	// message unmarshals "sessionId" and "violationCount"; this payload used
	// to carry "count" and no session at all, so both decoded to zero values
	// and every motion violation punished with session "" and violation 0.
	// JSON reports nothing for a name that is not there, so it looked fine.
	payload := map[string]interface{}{
		"pattern":        result.PatternName,
		"confidence":     result.Confidence,
		"severity":       severity,
		"violationCount": a.violationCount,
		"sessionId":      a.currentSessionId,
		"gameId":         a.currentGameId,
		"timestampMs":    result.EndTimeMs,
		"peakAccelX":     result.PeakAccelX,
		"peakAccelY":     result.PeakAccelY,
		"peakAccelZ":     result.PeakAccelZ,
	}

	msg := core.NewAgentMessage(core.MessageMotionViolation, a.GetID()).
		WithPayload(payload)

	a.GetMessageBus().Broadcast(msg)
}

func (a *MotionJudgeAgent) emitCalibrationComplete() {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageCalibrationComplete, a.GetID()).
		WithPayload(a.calibration)

	a.GetMessageBus().Broadcast(msg)
}

func (a *MotionJudgeAgent) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageMotionData,
			core.MessageGameStarted,
			core.MessageGameEnded,
			core.MessageGamePaused,
			core.MessageGameResumed,
			core.MessagePing,
			"motion_pattern_detected",
			core.MessageMotionViolation,
			core.MessageCalibrationComplete,
		},
		ProvidedServices: []string{
			"motion_detection",
			"pattern_recognition",
			"violation_detection",
			"sensor_calibration",
		},
		RequiredServices: []string{},
		Dependencies:     []string{},
		IsSingleton:      true,
	}
}

// Prevent unused import warnings
var _ = log.Println

// SensorsWired reports whether this judge has a motion data source.
//
// It is the worst-off of the three starved agents: SetMotionDataCallback is
// called nowhere in the codebase, not even in a test, so getMotionDataFunc
// is permanently nil and the polling loop in the detection goroutine does
// nothing on every tick. Its only other input is MessageMotionData, which
// nothing publishes. It cannot receive anything, and reports no violations
// forever — which looks exactly like good behaviour.
func (a *MotionJudgeAgent) SensorsWired() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.getMotionDataFunc != nil
}
