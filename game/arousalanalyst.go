// Package game provides arousal detection and analysis
package game

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// ArousalLevel represents the current arousal level
type ArousalLevel string

const (
	ArousalLevelNone     ArousalLevel = "none"
	ArousalLevelMinimal  ArousalLevel = "minimal"
	ArousalLevelLow      ArousalLevel = "low"
	ArousalLevelModerate ArousalLevel = "moderate"
	ArousalLevelHigh     ArousalLevel = "high"
	ArousalLevelVeryHigh ArousalLevel = "very_high"
	ArousalLevelExtreme  ArousalLevel = "extreme"
	ArousalLevelPlateau  ArousalLevel = "plateau"
	ArousalLevelPeak     ArousalLevel = "peak"
	ArousalLevelRecovery ArousalLevel = "recovery"
)

// ArousalState represents the arousal state
type ArousalState string

const (
	ArousalStateIdle       ArousalState = "idle"
	ArousalStateRising     ArousalState = "rising"
	ArousalStateStable     ArousalState = "stable"
	ArousalStateFalling    ArousalState = "falling"
	ArousalStatePlateauing ArousalState = "plateauing"
	ArousalStatePeaking    ArousalState = "peaking"
	ArousalStateRecovering ArousalState = "recovering"
	ArousalStateRefractory ArousalState = "refractory"
)

// ArousalPhase represents a phase in the arousal cycle
type ArousalPhase string

const (
	PhaseFlatline   ArousalPhase = "flatline"
	PhaseExcitation ArousalPhase = "excitation"
	PhasePlateau    ArousalPhase = "plateau"
	PhaseOrgasm     ArousalPhase = "orgasm"
	PhaseResolution ArousalPhase = "resolution"
	PhaseRefractory ArousalPhase = "refractory"
)

// ArousalSource represents the source of arousal data
type ArousalSource string

const (
	SourceNone        ArousalSource = "none"
	SourceSensor      ArousalSource = "sensor"
	SourceHeartRate   ArousalSource = "heart_rate"
	SourceBreathing   ArousalSource = "breathing"
	SourceMotion      ArousalSource = "motion"
	SourceTemperature ArousalSource = "temperature"
	SourcePressure    ArousalSource = "pressure"
	SourceUserInput   ArousalSource = "user_input"
	SourceInference   ArousalSource = "inference"
	SourceCombined    ArousalSource = "combined"
)

// ArousalMetric represents a single arousal metric
type ArousalMetric struct {
	Name       string        `json:"name"`
	Value      float64       `json:"value"`
	Unit       string        `json:"unit"`
	Min        float64       `json:"min"`
	Max        float64       `json:"max"`
	Normalized float64       `json:"normalized"`
	Weight     float64       `json:"weight"`
	Timestamp  time.Time     `json:"timestamp"`
	Source     ArousalSource `json:"source"`
	Trend      float64       `json:"trend"` // -1 to 1, negative=decreasing, positive=increasing
	Confidence float64       `json:"confidence"`
}

// ArousalTrend represents the trend of arousal
type ArousalTrend string

const (
	TrendUnknown        ArousalTrend = "unknown"
	TrendStable         ArousalTrend = "stable"
	TrendIncreasing     ArousalTrend = "increasing"
	TrendIncreasingFast ArousalTrend = "increasing_fast"
	TrendDecreasing     ArousalTrend = "decreasing"
	TrendDecreasingFast ArousalTrend = "decreasing_fast"
	TrendPeaking        ArousalTrend = "peaking"
	TrendBottoming      ArousalTrend = "bottoming"
)

// ArousalPrediction represents a prediction of future arousal
type ArousalPrediction struct {
	Timestamp      time.Time    `json:"timestamp"`
	PredictedTime  time.Time    `json:"predictedTime"`
	PredictedLevel ArousalLevel `json:"predictedLevel"`
	PredictedValue float64      `json:"predictedValue"`
	Confidence     float64      `json:"confidence"`
	TimeToPeakMs   int64        `json:"timeToPeakMs"`
	TimeToDropMs   int64        `json:"timeToDropMs"`
	RiskOfOrgasm   float64      `json:"riskOfOrgasm"`
	RiskOfDrop     float64      `json:"riskOfDrop"`
}

// ArousalCycle represents a complete arousal cycle
type ArousalCycle struct {
	ID           string             `json:"id"`
	StartTime    time.Time          `json:"startTime"`
	EndTime      time.Time          `json:"endTime"`
	DurationMs   int64              `json:"durationMs"`
	PeakLevel    float64            `json:"peakLevel"`
	PeakTime     time.Time          `json:"peakTime"`
	AverageLevel float64            `json:"averageLevel"`
	Phases       []ArousalPhaseData `json:"phases"`
	HadOrgasm    bool               `json:"hadOrgasm"`
	OrgasmTime   time.Time          `json:"orgasmTime,omitempty"`
	IsComplete   bool               `json:"isComplete"`
	Notes        string             `json:"notes"`
}

// ArousalPhaseData represents data for a specific phase
type ArousalPhaseData struct {
	Phase      ArousalPhase `json:"phase"`
	StartTime  time.Time    `json:"startTime"`
	EndTime    time.Time    `json:"endTime"`
	DurationMs int64        `json:"durationMs"`
	StartLevel float64      `json:"startLevel"`
	EndLevel   float64      `json:"endLevel"`
	PeakLevel  float64      `json:"peakLevel"`
	Average    float64      `json:"average"`
}

// ArousalPattern represents an identified arousal pattern
type ArousalPattern struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Type          string          `json:"type"`
	Matches       int             `json:"matches"`
	LastMatchTime time.Time       `json:"lastMatchTime"`
	Confidence    float64         `json:"confidence"`
	Pattern       []ArousalMetric `json:"pattern"`
}

// ArousalThreshold represents an arousal threshold
type ArousalThreshold struct {
	Name        string    `json:"name"`
	Value       float64   `json:"value"` // 0.0 to 1.0
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	Triggered   bool      `json:"triggered"`
	TriggerTime time.Time `json:"triggerTime"`
	CooldownMs  int64     `json:"cooldownMs"`
	Action      string    `json:"action"`
}

// ArousalStatistics represents arousal statistics
type ArousalStatistics struct {
	TotalMeasurements    int     `json:"totalMeasurements"`
	TotalCycles          int     `json:"totalCycles"`
	TotalTimeMs          int64   `json:"totalTimeMs"`
	AverageLevel         float64 `json:"averageLevel"`
	PeakLevel            float64 `json:"peakLevel"`
	LowestLevel          float64 `json:"lowestLevel"`
	AverageCycleDuration int64   `json:"averageCycleDuration"`
	AveragePeakLevel     float64 `json:"averagePeakLevel"`
	TotalOrgasms         int     `json:"totalOrgasms"`
	OrgasmsPerCycle      float64 `json:"orgasmsPerCycle"`

	LevelDistribution map[string]int `json:"levelDistribution"`
	PhaseDistribution map[string]int `json:"phaseDistribution"`

	LongestCycleMs   int64   `json:"longestCycleMs"`
	ShortestCycleMs  int64   `json:"shortestCycleMs"`
	LongestPeakLevel float64 `json:"longestPeakLevel"`

	FirstMeasurementTime time.Time `json:"firstMeasurementTime"`
	LastMeasurementTime  time.Time `json:"lastMeasurementTime"`
}

// ArousalDetection represents a single arousal detection
type ArousalDetection struct {
	ID                string              `json:"id"`
	Timestamp         time.Time           `json:"timestamp"`
	Level             float64             `json:"level"` // 0.0 to 1.0
	ArousalLevel      ArousalLevel        `json:"arousalLevel"`
	State             ArousalState        `json:"state"`
	Phase             ArousalPhase        `json:"phase"`
	Trend             ArousalTrend        `json:"trend"`
	Value             float64             `json:"value"`      // Raw value
	Normalized        float64             `json:"normalized"` // 0.0 to 1.0
	Sources           []ArousalSource     `json:"sources"`
	Metrics           []ArousalMetric     `json:"metrics"`
	Confidence        float64             `json:"confidence"`
	ThresholdsCrossed []string            `json:"thresholdsCrossed"`
	Predictions       []ArousalPrediction `json:"predictions"`
	CycleID           string              `json:"cycleId"`
	IsOrgasm          bool                `json:"isOrgasm"`
	IsPeak            bool                `json:"isPeak"`
	IsTrough          bool                `json:"isTrough"`

	// Context
	GameID    string `json:"gameId"`
	SessionID string `json:"sessionId"`

	// Metadata
	Notes string `json:"notes"`
}

// =============================================================================
// Configuration
// =============================================================================

// ArousalConfig holds configuration for the ArousalAnalyst
type ArousalConfig struct {
	// Analysis settings
	AnalysisIntervalMs  int     `json:"analysisIntervalMs"`
	MinConfidence       float64 `json:"minConfidence"`
	SmoothingFactor     float64 `json:"smoothingFactor"`
	UseMovingAverage    bool    `json:"useMovingAverage"`
	MovingAverageWindow int     `json:"movingAverageWindow"`

	// Threshold settings
	EnableThresholds         bool    `json:"enableThresholds"`
	EdgeDetectionThreshold   float64 `json:"edgeDetectionThreshold"`
	OrgasmDetectionThreshold float64 `json:"orgasmDetectionThreshold"`
	PlateauThreshold         float64 `json:"plateauThreshold"`
	RecoveryThreshold        float64 `json:"recoveryThreshold"`

	// Detection settings
	EnableEdgeDetection    bool `json:"enableEdgeDetection"`
	EnableOrgasmDetection  bool `json:"enableOrgasmDetection"`
	EnablePatternDetection bool `json:"enablePatternDetection"`
	EnableCycleDetection   bool `json:"enableCycleDetection"`
	EnablePrediction       bool `json:"enablePrediction"`

	// Metric weights
	HeartRateWeight   float64 `json:"heartRateWeight"`
	BreathingWeight   float64 `json:"breathingWeight"`
	MotionWeight      float64 `json:"motionWeight"`
	TemperatureWeight float64 `json:"temperatureWeight"`
	PressureWeight    float64 `json:"pressureWeight"`
	SensorWeight      float64 `json:"sensorWeight"`

	// Cycle detection
	MinCycleDurationMs int64   `json:"minCycleDurationMs"`
	MaxCycleDurationMs int64   `json:"maxCycleDurationMs"`
	CycleSensitivity   float64 `json:"cycleSensitivity"`

	// Pattern detection
	PatternMinLength           int     `json:"patternMinLength"`
	PatternMaxLength           int     `json:"patternMaxLength"`
	PatternSimilarityThreshold float64 `json:"patternSimilarityThreshold"`

	// Behavior
	NotifyOnEdge      bool `json:"notifyOnEdge"`
	NotifyOnOrgasm    bool `json:"notifyOnOrgasm"`
	NotifyOnThreshold bool `json:"notifyOnThreshold"`
	TrackStatistics   bool `json:"trackStatistics"`

	// Defaults
	DefaultSessionDurationMs int64 `json:"defaultSessionDurationMs"`

	// Context
	GameID    string `json:"gameId"`
	SessionID string `json:"sessionId"`
}

// DefaultArousalConfig returns a default configuration
func DefaultArousalConfig() ArousalConfig {
	return ArousalConfig{
		AnalysisIntervalMs:  100,
		MinConfidence:       0.6,
		SmoothingFactor:     0.3,
		UseMovingAverage:    true,
		MovingAverageWindow: 10,

		EnableThresholds:         true,
		EdgeDetectionThreshold:   0.85,
		OrgasmDetectionThreshold: 0.95,
		PlateauThreshold:         0.90,
		RecoveryThreshold:        0.30,

		EnableEdgeDetection:    true,
		EnableOrgasmDetection:  true,
		EnablePatternDetection: true,
		EnableCycleDetection:   true,
		EnablePrediction:       true,

		HeartRateWeight:   0.25,
		BreathingWeight:   0.20,
		MotionWeight:      0.15,
		TemperatureWeight: 0.10,
		PressureWeight:    0.15,
		SensorWeight:      0.15,

		MinCycleDurationMs: 30000,   // 30 seconds
		MaxCycleDurationMs: 1800000, // 30 minutes
		CycleSensitivity:   0.75,

		PatternMinLength:           5,
		PatternMaxLength:           50,
		PatternSimilarityThreshold: 0.85,

		NotifyOnEdge:      true,
		NotifyOnOrgasm:    true,
		NotifyOnThreshold: true,
		TrackStatistics:   true,

		DefaultSessionDurationMs: 3600000, // 1 hour
	}
}

// =============================================================================
// Arousal Analyst Agent
// =============================================================================

// ArousalAnalyst analyzes arousal levels and patterns
type ArousalAnalyst struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config ArousalConfig

	// State
	isActive bool

	// stopAnalysis closes when the agent stops, so the analysis goroutine
	// exits. Without it the loop ran forever: Stop set isActive false and the
	// goroutine kept ticking and reading it, which is both a leak and a data
	// race.
	stopAnalysis        chan struct{}
	currentLevel        float64
	currentArousalLevel ArousalLevel
	currentState        ArousalState
	currentPhase        ArousalPhase
	currentTrend        ArousalTrend

	// Metrics
	metrics     []ArousalMetric
	lastMetrics map[string]ArousalMetric

	// History
	detectionHistory []ArousalDetection
	levelHistory     []float64
	// rawLevelHistory holds the levels computed straight from the sensors,
	// before any smoothing. The moving average runs over THESE. levelHistory
	// holds the published output, which is what the exponential smoothing
	// below works against; averaging the output into itself is a feedback
	// loop, not a filter.
	rawLevelHistory []float64

	// Cycle tracking
	currentCycle *ArousalCycle
	// refractoryPeriod is how long after a cycle ends before a new one may
	// begin. A field rather than a literal so the timer can be tested
	// without a ten-second wait.
	refractoryPeriod time.Duration
	cycleHistory     []ArousalCycle

	// Pattern tracking
	patterns       map[string]ArousalPattern
	activePatterns map[string]ArousalPattern

	// Thresholds
	thresholds map[string]ArousalThreshold

	// Statistics
	stats ArousalStatistics

	// Prediction
	lastPredictions []ArousalPrediction

	// Hardware callbacks (to be set by integration)
	readHeartRateSensor   func() (float64, error)
	readBreathingSensor   func() (float64, error)
	readMotionSensor      func() (float64, error)
	readTemperatureSensor func() (float64, error)
	readPressureSensor    func() (float64, error)
	readGenericSensor     func(name string) (float64, error)

	// Counters
	detectionCounter int
	cycleCounter     int
	patternCounter   int
}

// NewArousalAnalyst creates a new ArousalAnalyst
func NewArousalAnalyst() *ArousalAnalyst {
	analyst := &ArousalAnalyst{
		BaseAgent: core.NewBaseAgent(
			"arousal_analyst",
			"Arousal Analyst",
			"Analyzes arousal levels, patterns, and predicts orgasms",
		),
		config:              DefaultArousalConfig(),
		refractoryPeriod:    10 * time.Second,
		isActive:            false,
		currentLevel:        0.0,
		currentArousalLevel: ArousalLevelNone,
		currentState:        ArousalStateIdle,
		currentPhase:        PhaseFlatline,
		currentTrend:        TrendUnknown,
		metrics:             make([]ArousalMetric, 0),
		lastMetrics:         make(map[string]ArousalMetric),
		detectionHistory:    make([]ArousalDetection, 0),
		levelHistory:        make([]float64, 0),
		rawLevelHistory:     make([]float64, 0),
		cycleHistory:        make([]ArousalCycle, 0),
		patterns:            make(map[string]ArousalPattern),
		activePatterns:      make(map[string]ArousalPattern),
		thresholds:          make(map[string]ArousalThreshold),
		stats: ArousalStatistics{
			LevelDistribution: make(map[string]int),
			PhaseDistribution: make(map[string]int),
		},
		lastPredictions: make([]ArousalPrediction, 0),
	}

	// Set agent properties
	config := analyst.GetConfig()
	config.Priority = core.AgentPriorityHigh
	config.Enabled = true
	config.AutoStart = true
	analyst.SetConfig(config)

	// Initialize thresholds
	analyst.initializeThresholds()

	return analyst
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (a *ArousalAnalyst) Initialize(config core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(config); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = false
	a.metrics = make([]ArousalMetric, 0)
	a.lastMetrics = make(map[string]ArousalMetric)
	a.detectionHistory = make([]ArousalDetection, 0)
	a.levelHistory = make([]float64, 0)
	a.rawLevelHistory = make([]float64, 0)
	a.currentCycle = nil
	a.cycleHistory = make([]ArousalCycle, 0)
	a.patterns = make(map[string]ArousalPattern)
	a.activePatterns = make(map[string]ArousalPattern)
	a.thresholds = make(map[string]ArousalThreshold)
	a.lastPredictions = make([]ArousalPrediction, 0)
	a.stats = ArousalStatistics{
		LevelDistribution: make(map[string]int),
		PhaseDistribution: make(map[string]int),
	}

	// Initialize thresholds
	a.initializeThresholds()

	// Set up message handlers
	a.setupMessageHandlers()

	// Start analysis loop
	a.stopAnalysis = make(chan struct{})
	go a.startAnalysisLoop(a.stopAnalysis)

	a.LogInfo("ArousalAnalyst initialized")
	return nil
}

// Start starts the agent
func (a *ArousalAnalyst) Start() error {
	if err := a.BaseAgent.Start(); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = true

	// Restart the loop if a previous Stop shut it down, so Start after Stop
	// leaves a working analyst rather than a blind one.
	if a.stopAnalysis == nil {
		a.stopAnalysis = make(chan struct{})
		go a.startAnalysisLoop(a.stopAnalysis)
	}

	a.LogInfo("ArousalAnalyst started - arousal analysis active")
	return nil
}

// Stop stops the agent
func (a *ArousalAnalyst) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = false

	// Stop the analysis goroutine, once.
	if a.stopAnalysis != nil {
		close(a.stopAnalysis)
		a.stopAnalysis = nil
	}

	// End current cycle if active
	if a.currentCycle != nil {
		a.currentCycle.EndTime = time.Now()
		a.currentCycle.DurationMs = a.currentCycle.EndTime.Sub(a.currentCycle.StartTime).Milliseconds()
		a.currentCycle.IsComplete = true
		a.cycleHistory = append(a.cycleHistory, *a.currentCycle)
		a.currentCycle = nil
	}

	return a.BaseAgent.Stop()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (a *ArousalAnalyst) SetConfig(config core.AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.BaseAgent.SetConfig(config)
}

// SetArousalConfig sets the arousal-specific configuration
func (a *ArousalAnalyst) SetArousalConfig(config ArousalConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.config = config
	a.LogInfo("Arousal configuration updated")
}

// =============================================================================
// Hardware Integration
// =============================================================================

// SetSensorCallbacks sets the sensor callback functions
func (a *ArousalAnalyst) SetSensorCallbacks(
	heartRateFunc func() (float64, error),
	breathingFunc func() (float64, error),
	motionFunc func() (float64, error),
	tempFunc func() (float64, error),
	pressureFunc func() (float64, error),
	genericFunc func(name string) (float64, error),
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.readHeartRateSensor = heartRateFunc
	a.readBreathingSensor = breathingFunc
	a.readMotionSensor = motionFunc
	a.readTemperatureSensor = tempFunc
	a.readPressureSensor = pressureFunc
	a.readGenericSensor = genericFunc

	a.LogInfo("Sensor callbacks set")
}

// =============================================================================
// Initialization
// =============================================================================

func (a *ArousalAnalyst) initializeThresholds() {
	// Edge detection threshold
	a.thresholds["edge"] = ArousalThreshold{
		Name:        "Edge Detection",
		Value:       a.config.EdgeDetectionThreshold,
		Description: "Threshold for detecting an edge",
		Enabled:     a.config.EnableEdgeDetection,
		CooldownMs:  5000,
		Action:      "notify",
	}

	// Orgasm detection threshold
	a.thresholds["orgasm"] = ArousalThreshold{
		Name:        "Orgasm Detection",
		Value:       a.config.OrgasmDetectionThreshold,
		Description: "Threshold for detecting an orgasm",
		Enabled:     a.config.EnableOrgasmDetection,
		CooldownMs:  10000,
		Action:      "notify",
	}

	// Plateau threshold
	a.thresholds["plateau"] = ArousalThreshold{
		Name:        "Plateau",
		Value:       a.config.PlateauThreshold,
		Description: "Threshold for plateau detection",
		Enabled:     a.config.EnableCycleDetection,
		CooldownMs:  0,
		Action:      "log",
	}

	// Recovery threshold
	a.thresholds["recovery"] = ArousalThreshold{
		Name:        "Recovery",
		Value:       a.config.RecoveryThreshold,
		Description: "Threshold for recovery detection",
		Enabled:     true,
		CooldownMs:  0,
		Action:      "log",
	}

	// Custom thresholds
	a.thresholds["high"] = ArousalThreshold{
		Name:        "High Arousal",
		Value:       0.75,
		Description: "High arousal level",
		Enabled:     true,
		CooldownMs:  0,
		Action:      "log",
	}

	a.thresholds["moderate"] = ArousalThreshold{
		Name:        "Moderate Arousal",
		Value:       0.5,
		Description: "Moderate arousal level",
		Enabled:     true,
		CooldownMs:  0,
		Action:      "log",
	}

	a.thresholds["low"] = ArousalThreshold{
		Name:        "Low Arousal",
		Value:       0.25,
		Description: "Low arousal level",
		Enabled:     true,
		CooldownMs:  0,
		Action:      "log",
	}
}

// =============================================================================
// Analysis Loop
// =============================================================================

func (a *ArousalAnalyst) startAnalysisLoop(stop <-chan struct{}) {
	a.mu.RLock()
	interval := a.config.AnalysisIntervalMs
	a.mu.RUnlock()
	if interval <= 0 {
		interval = 100
	}

	ticker := time.NewTicker(time.Duration(interval) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			a.analyze()
		}
	}
}

func (a *ArousalAnalyst) analyze() {
	// The WHOLE analysis holds the write lock.
	//
	// Only the isActive read used to be locked. Everything after it -
	// the metrics, levelHistory, cycleHistory, currentCycle, the current
	// level/state/phase/trend, the detection history and the statistics -
	// was read and written with no lock at all, while Stop() and every
	// Get*() accessor took one. The race detector found nine distinct races
	// the first time this agent was run with live sensors.
	//
	// Holding it across the whole body is safe here because nothing in the
	// body delivers on the message bus: the two emits are started with `go`,
	// and the cycle and threshold helpers only touch local state. GetConfig()
	// is the BaseAgent's own lock, not this one.
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.isActive {
		return
	}

	// Read all sensors
	a.readSensorsLocked()

	// Calculate arousal level
	level, normalized, confidence := a.calculateArousalLevel()

	// Classify level
	arousalLevel := a.classifyArousalLevel(normalized)

	// Determine state
	state := a.determineArousalState(normalized, level)

	// Determine phase
	phase := a.determineArousalPhase(normalized, state)

	// Determine trend
	trend := a.determineTrend()

	// Create detection
	detection := a.createDetection(level, normalized, confidence, arousalLevel, state, phase, trend)

	// Check thresholds
	detection.ThresholdsCrossed = a.checkThresholds(normalized)

	// Make predictions
	if a.config.EnablePrediction {
		detection.Predictions = a.predictArousal(normalized, trend)
	}

	// Check for edge: the MOMENT the level crosses the edge threshold.
	//
	// There is one definition of the edge here, and it is
	// EdgeDetectionThreshold. There used to be two that had to coincide on a
	// single pass - a band-index crossing AND a threshold test - calibrated
	// to different numbers: the band crossing fired when the level reached
	// ArousalLevelHigh at 0.75, while the inner test demanded 0.85. The
	// crossing pass therefore failed the threshold, and no later pass was a
	// crossing, so the edge was lost outright.
	//
	// The test was also negated, which had the opposite effect: the edge
	// fired on every pass EXCEPT the crossing. With the analysis loop running
	// every 100ms, sustained high arousal emitted ten edges a second, each
	// driving the consequence director and, on wired hardware, a TENS shock.
	// An edge is a moment, not a state.
	crossedEdge := a.currentLevel < a.config.EdgeDetectionThreshold &&
		normalized >= a.config.EdgeDetectionThreshold
	if a.config.EnableEdgeDetection && crossedEdge {
		detection.IsPeak = true
		detection.IsOrgasm = false

		// Emit edge detected
		go a.emitEdgeDetected(detection)

		// Start cycle if not already started
		if a.currentCycle == nil {
			a.startNewCycle(detection)
		}
	}

	// Check for orgasm
	if a.config.EnableOrgasmDetection && normalized >= a.config.OrgasmDetectionThreshold {
		detection.IsOrgasm = true
		detection.IsPeak = true

		// Emit orgasm detected
		go a.emitOrgasmDetected(detection)

		// End current cycle
		if a.currentCycle != nil {
			a.endCurrentCycle(detection, true)
		}
	}

	// Update current state
	a.currentLevel = normalized
	a.currentArousalLevel = arousalLevel
	a.currentState = state
	a.currentPhase = phase
	a.currentTrend = trend

	// Store detection
	a.storeDetection(detection)

	// Update history
	a.levelHistory = append(a.levelHistory, normalized)
	if len(a.levelHistory) > 1000 {
		a.levelHistory = a.levelHistory[1:]
	}

	// Update statistics
	a.updateStatistics(detection)

	// Store last metrics
	a.storeLastMetrics()

	// Check for cycle transitions
	a.checkCycleTransitions(detection)

	// Emit detection
	a.emitArousalDetected(detection)
}

// =============================================================================
// Sensor Reading
// =============================================================================

// readSensorsLocked reads every wired sensor. The caller holds a.mu for
// writing: this is called from analyze(), which holds it across the whole
// analysis, and sync.RWMutex is not reentrant.
func (a *ArousalAnalyst) readSensorsLocked() {
	// Clear current metrics
	a.metrics = make([]ArousalMetric, 0)

	// Read heart rate
	if a.readHeartRateSensor != nil {
		value, err := a.readHeartRateSensor()
		if err == nil {
			metric := a.createMetric("heart_rate", value, "bpm", SourceHeartRate, 40, 220)
			a.metrics = append(a.metrics, metric)
		}
	}

	// Read breathing
	if a.readBreathingSensor != nil {
		value, err := a.readBreathingSensor()
		if err == nil {
			metric := a.createMetric("breathing_rate", value, "bpm", SourceBreathing, 8, 60)
			a.metrics = append(a.metrics, metric)
		}
	}

	// Read motion
	if a.readMotionSensor != nil {
		value, err := a.readMotionSensor()
		if err == nil {
			metric := a.createMetric("motion", value, "mm", SourceMotion, 0, 100)
			a.metrics = append(a.metrics, metric)
		}
	}

	// Read temperature
	if a.readTemperatureSensor != nil {
		value, err := a.readTemperatureSensor()
		if err == nil {
			metric := a.createMetric("temperature", value, "C", SourceTemperature, 35, 42)
			a.metrics = append(a.metrics, metric)
		}
	}

	// Read pressure.
	//
	// DELIBERATELY NOT WIRED. Vacuum pressure is the machine's own output,
	// not a measurement of the person: feeding it back in as arousal makes a
	// loop, where the pump working harder reads as the person responding more
	// and escalates the consequences that drive the pump. The other inputs
	// here all measure someone. Decided 2026-12-24.
	//
	// If that is ever revisited, note that this channel is calibrated for
	// BAROMETRIC pressure - hectopascals, 0..1000 - while the machine's
	// sensor reports vacuum in mmHg over 0..78.8. The whole span of the real
	// sensor normalises into the bottom 8% here, and the -1.0 that
	// adc.PressureFromRaw returns for a RAILED sensor - maximum vacuum, past
	// the emergency stop - clamps to 0.0 and reads as no arousal at all.
	// Recalibrate the range and handle the rail sentinel before trusting it.
	if a.readPressureSensor != nil {
		value, err := a.readPressureSensor()
		if err == nil {
			metric := a.createMetric("pressure", value, "hPa", SourcePressure, 0, 1000)
			a.metrics = append(a.metrics, metric)
		}
	}

	// Add timestamp
	timestamp := time.Now()
	for i := range a.metrics {
		a.metrics[i].Timestamp = timestamp
	}
}

// createMetric creates an arousal metric from a raw value
func (a *ArousalAnalyst) createMetric(name string, value float64, unit string, source ArousalSource, min, max float64) ArousalMetric {
	// Normalize value
	normalized := a.normalizeValue(value, min, max)

	// Get weight
	weight := a.getMetricWeight(name)

	// Calculate trend (simplified)
	trend := 0.0
	if lastMetric, ok := a.lastMetrics[name]; ok {
		trend = normalized - lastMetric.Normalized
	}

	return ArousalMetric{
		Name:       name,
		Value:      value,
		Unit:       unit,
		Min:        min,
		Max:        max,
		Normalized: normalized,
		Weight:     weight,
		Timestamp:  time.Now(),
		Source:     source,
		Trend:      trend,
		Confidence: 1.0, // Sensor readings have high confidence
	}
}

// normalizeValue normalizes a value between min and max to 0-1
func (a *ArousalAnalyst) normalizeValue(value, min, max float64) float64 {
	if max <= min {
		return 0.5
	}

	// Clamp value
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}

	// Normalize
	return (value - min) / (max - min)
}

// getMetricWeight returns the weight for a metric
func (a *ArousalAnalyst) getMetricWeight(name string) float64 {
	switch name {
	case "heart_rate":
		return a.config.HeartRateWeight
	case "breathing_rate":
		return a.config.BreathingWeight
	case "motion":
		return a.config.MotionWeight
	case "temperature":
		return a.config.TemperatureWeight
	case "pressure":
		return a.config.PressureWeight
	default:
		return a.config.SensorWeight
	}
}

// storeLastMetrics stores the current metrics as last metrics
func (a *ArousalAnalyst) storeLastMetrics() {
	a.lastMetrics = make(map[string]ArousalMetric)
	for _, metric := range a.metrics {
		a.lastMetrics[metric.Name] = metric
	}
}

// =============================================================================
// Arousal Calculation
// =============================================================================

// calculateArousalLevel calculates the overall arousal level
func (a *ArousalAnalyst) calculateArousalLevel() (float64, float64, float64) {
	if len(a.metrics) == 0 {
		return 0, 0, 0
	}

	// Calculate weighted sum
	totalWeight := 0.0
	weightedSum := 0.0

	for _, metric := range a.metrics {
		weightedSum += metric.Normalized * metric.Weight
		totalWeight += metric.Weight
	}

	// Normalize
	level := 0.0
	if totalWeight > 0 {
		level = weightedSum / totalWeight
	}

	// Record what the sensors actually said, before any smoothing touches it.
	a.rawLevelHistory = append(a.rawLevelHistory, level)
	if len(a.rawLevelHistory) > 1000 {
		a.rawLevelHistory = a.rawLevelHistory[1:]
	}

	// Apply the moving average over the RAW readings, current one included.
	//
	// This used to average levelHistory - the published OUTPUT - and assign
	// the result over `level`, discarding the reading just computed. An
	// average of its own past averages has no input at all, and a window full
	// of zeros averages to zero forever: an analyst that started calm read
	// 0.000 with the sensor at its minimum and still read 0.000 with the
	// sensor pinned at its MAXIMUM. The sensors had stopped reaching the
	// output entirely.
	if a.config.UseMovingAverage && a.config.MovingAverageWindow > 1 {
		sum := 0.0
		n := 0
		for i := len(a.rawLevelHistory) - 1; i >= 0 && n < a.config.MovingAverageWindow; i-- {
			sum += a.rawLevelHistory[i]
			n++
		}
		if n > 0 {
			level = sum / float64(n)
		}
	}

	// Then smooth that against the last published level. This stage is a
	// genuine exponential filter: it reads the output, which is what an EMA
	// is supposed to do.
	if len(a.levelHistory) > 0 && a.config.SmoothingFactor > 0 {
		lastLevel := a.levelHistory[len(a.levelHistory)-1]
		level = lastLevel*(1-a.config.SmoothingFactor) + level*a.config.SmoothingFactor
	}

	// Clamp to 0-1
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}

	// Confidence based on number of metrics
	confidence := a.calculateConfidence()

	return level, level, confidence
}

// calculateConfidence calculates the confidence of the arousal measurement
func (a *ArousalAnalyst) calculateConfidence() float64 {
	if len(a.metrics) == 0 {
		return 0
	}

	// Base confidence on number of metrics
	confidence := float64(len(a.metrics)) / 6.0 // 6 possible sensors

	// Reduce confidence if smoothing is high
	if a.config.SmoothingFactor > 0.5 {
		confidence *= (1 - a.config.SmoothingFactor) * 2
	}

	// Ensure minimum confidence
	if confidence < a.config.MinConfidence {
		confidence = a.config.MinConfidence
	}

	return confidence
}

// =============================================================================
// Classification
// =============================================================================

// classifyArousalLevel classifies the arousal level
func (a *ArousalAnalyst) classifyArousalLevel(normalized float64) ArousalLevel {
	switch {
	case normalized >= 0.95:
		return ArousalLevelPeak
	case normalized >= 0.90:
		return ArousalLevelExtreme
	case normalized >= 0.85:
		return ArousalLevelVeryHigh
	case normalized >= 0.75:
		return ArousalLevelHigh
	case normalized >= 0.60:
		return ArousalLevelModerate
	case normalized >= 0.40:
		return ArousalLevelLow
	case normalized >= 0.15:
		return ArousalLevelMinimal
	default:
		return ArousalLevelNone
	}
}

// determineArousalState determines the arousal state
func (a *ArousalAnalyst) determineArousalState(normalized float64, level float64) ArousalState {
	// If we don't have history, we're stable
	if len(a.levelHistory) < 2 {
		return ArousalStateStable
	}

	// Get trend
	lastLevel := a.levelHistory[len(a.levelHistory)-2]
	trend := normalized - lastLevel

	// Determine state based on level and trend
	if normalized >= a.config.OrgasmDetectionThreshold {
		return ArousalStatePeaking
	}

	if normalized >= a.config.PlateauThreshold {
		if math.Abs(trend) < 0.01 {
			return ArousalStatePlateauing
		}
		if trend > 0 {
			return ArousalStateRising
		}
		return ArousalStateFalling
	}

	if normalized >= a.config.EdgeDetectionThreshold {
		if trend > 0.01 {
			return ArousalStateRising
		}
		return ArousalStateFalling
	}

	if normalized < a.config.RecoveryThreshold {
		return ArousalStateRecovering
	}

	if trend > 0.01 {
		return ArousalStateRising
	}
	if trend < -0.01 {
		return ArousalStateFalling
	}

	return ArousalStateStable
}

// determineArousalPhase determines the arousal phase
func (a *ArousalAnalyst) determineArousalPhase(normalized float64, state ArousalState) ArousalPhase {
	switch state {
	case ArousalStatePeaking, ArousalStatePlateauing:
		if normalized >= a.config.OrgasmDetectionThreshold {
			return PhaseOrgasm
		}
		return PhasePlateau
	case ArousalStateRising:
		if normalized < 0.25 {
			return PhaseExcitation
		}
		return PhasePlateau
	case ArousalStateFalling:
		if normalized < a.config.RecoveryThreshold {
			return PhaseResolution
		}
		return PhasePlateau
	case ArousalStateRecovering:
		return PhaseResolution
	case ArousalStateStable:
		if normalized < 0.15 {
			return PhaseFlatline
		}
		return PhaseExcitation
	case ArousalStateRefractory:
		return PhaseRefractory
	default:
		return PhaseExcitation
	}
}

// determineTrend determines the trend
func (a *ArousalAnalyst) determineTrend() ArousalTrend {
	if len(a.levelHistory) < 2 {
		return TrendUnknown
	}

	// Get last few levels for trend analysis
	window := 5
	if len(a.levelHistory) < window {
		window = len(a.levelHistory)
	}

	start := len(a.levelHistory) - window
	levels := a.levelHistory[start:]

	// Calculate slope
	sumX := 0.0
	sumY := 0.0
	sumXY := 0.0
	sumX2 := 0.0

	for i, level := range levels {
		sumX += float64(i)
		sumY += level
		sumXY += float64(i) * level
		sumX2 += float64(i) * float64(i)
	}

	n := float64(window)
	slope := (n*sumXY - sumX*sumY) / (n*sumX2 - sumX*sumX)

	// Classify trend
	if slope > 0.05 {
		return TrendIncreasingFast
	}
	if slope > 0.01 {
		return TrendIncreasing
	}
	if slope < -0.05 {
		return TrendDecreasingFast
	}
	if slope < -0.01 {
		return TrendDecreasing
	}

	return TrendStable
}

// =============================================================================
// Threshold Checking
// =============================================================================

// checkThresholds checks which thresholds have been crossed
func (a *ArousalAnalyst) checkThresholds(normalized float64) []string {
	crossed := make([]string, 0)

	for id, threshold := range a.thresholds {
		if !threshold.Enabled {
			continue
		}

		// Check cooldown
		if threshold.CooldownMs > 0 {
			if time.Since(threshold.TriggerTime).Milliseconds() < threshold.CooldownMs {
				continue
			}
		}

		// Check if crossed
		prevNormalized := 0.0
		if len(a.levelHistory) > 0 {
			prevNormalized = a.levelHistory[len(a.levelHistory)-1]
		}

		// Crossing up
		if prevNormalized < threshold.Value && normalized >= threshold.Value {
			threshold.Triggered = true
			threshold.TriggerTime = time.Now()
			crossed = append(crossed, id)

			// Emit threshold crossed
			go a.emitThresholdCrossed(id, threshold, normalized, true)
		}

		// Crossing down
		if prevNormalized >= threshold.Value && normalized < threshold.Value {
			threshold.Triggered = false
			threshold.TriggerTime = time.Now()
			crossed = append(crossed, id+"_down")

			// Emit threshold crossed
			go a.emitThresholdCrossed(id, threshold, normalized, false)
		}

		// Update threshold
		a.thresholds[id] = threshold
	}

	return crossed
}

// =============================================================================
// Detection Management
// =============================================================================

// createDetection creates an arousal detection
func (a *ArousalAnalyst) createDetection(
	level, normalized, confidence float64,
	arousalLevel ArousalLevel,
	state ArousalState,
	phase ArousalPhase,
	trend ArousalTrend,
) ArousalDetection {
	// Get sources
	sources := make([]ArousalSource, 0)
	for _, metric := range a.metrics {
		sources = append(sources, metric.Source)
	}

	// Remove duplicates
	sources = removeDuplicates(sources)

	// Get cycle ID
	cycleID := ""
	if a.currentCycle != nil {
		cycleID = a.currentCycle.ID
	}

	return ArousalDetection{
		ID:           a.generateDetectionID(),
		Timestamp:    time.Now(),
		Level:        level,
		ArousalLevel: arousalLevel,
		State:        state,
		Phase:        phase,
		Trend:        trend,
		Value:        level,
		Normalized:   normalized,
		Sources:      sources,
		Metrics:      a.metrics,
		Confidence:   confidence,
		CycleID:      cycleID,
		GameID:       a.GetConfig().GameID,
		SessionID:    a.GetConfig().SessionID,
	}
}

// storeDetection stores a detection
func (a *ArousalAnalyst) storeDetection(detection ArousalDetection) {
	a.detectionHistory = append(a.detectionHistory, detection)

	// Keep history size reasonable
	if len(a.detectionHistory) > 10000 {
		a.detectionHistory = a.detectionHistory[len(a.detectionHistory)-10000:]
	}
}

// =============================================================================
// Cycle Management
// =============================================================================

// startNewCycle starts a new arousal cycle
func (a *ArousalAnalyst) startNewCycle(detection ArousalDetection) {
	cycle := &ArousalCycle{
		ID:         a.generateCycleID(),
		StartTime:  time.Now(),
		PeakLevel:  0,
		Phases:     make([]ArousalPhaseData, 0),
		HadOrgasm:  false,
		IsComplete: false,
	}

	// Add initial phase
	phase := ArousalPhaseData{
		Phase:      detection.Phase,
		StartTime:  time.Now(),
		StartLevel: detection.Normalized,
		EndLevel:   detection.Normalized,
		PeakLevel:  detection.Normalized,
		Average:    detection.Normalized,
	}
	cycle.Phases = append(cycle.Phases, phase)

	a.currentCycle = cycle
	a.cycleHistory = append(a.cycleHistory, *cycle)

	a.emitCycleStarted(*cycle)
	a.LogInfo(fmt.Sprintf("New arousal cycle started: %s", cycle.ID))
}

// endCurrentCycle ends the current cycle
func (a *ArousalAnalyst) endCurrentCycle(detection ArousalDetection, hadOrgasm bool) {
	if a.currentCycle == nil {
		return
	}

	cycle := a.currentCycle
	cycle.EndTime = time.Now()
	cycle.DurationMs = cycle.EndTime.Sub(cycle.StartTime).Milliseconds()
	cycle.HadOrgasm = hadOrgasm

	// Update last phase
	if len(cycle.Phases) > 0 {
		lastPhase := &cycle.Phases[len(cycle.Phases)-1]
		lastPhase.EndTime = time.Now()
		lastPhase.EndLevel = detection.Normalized
		lastPhase.DurationMs = lastPhase.EndTime.Sub(lastPhase.StartTime).Milliseconds()

		// Update average
		lastPhase.Average = (lastPhase.StartLevel + lastPhase.EndLevel) / 2
		if lastPhase.PeakLevel < detection.Normalized {
			lastPhase.PeakLevel = detection.Normalized
		}

		// Update cycle peak
		if cycle.PeakLevel < lastPhase.PeakLevel {
			cycle.PeakLevel = lastPhase.PeakLevel
		}
	}

	// Calculate cycle statistics
	cycle.IsComplete = true

	// Update statistics
	a.stats.TotalCycles++
	a.stats.TotalTimeMs += cycle.DurationMs

	if hadOrgasm {
		a.stats.TotalOrgasms++
	}

	// Emit cycle ended
	a.emitCycleEnded(*cycle)

	a.LogInfo(fmt.Sprintf("Arousal cycle ended: %s (duration: %dms, peak: %.2f, orgasm: %v)",
		cycle.ID, cycle.DurationMs, cycle.PeakLevel, hadOrgasm))

	// Clear the cycle once the refractory period is up, so a new one may
	// begin.
	//
	// This wrote a.currentCycle with NO LOCK, while seven other sites read
	// it under a.mu, and one of these goroutines is armed per cycle end so
	// several overlap — the race detector caught two writing the same word.
	//
	// It also cleared unconditionally. If a new cycle had begun in the
	// meantime, which is exactly what the refractory ending allows, the old
	// cycle's timer destroyed the live one. It now clears only the cycle it
	// was armed for.
	done := a.currentCycle
	period := a.refractoryPeriod
	go func() {
		time.Sleep(period)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.currentCycle == done {
			a.currentCycle = nil
		}
	}()
}

// checkCycleTransitions checks for phase transitions within a cycle
func (a *ArousalAnalyst) checkCycleTransitions(detection ArousalDetection) {
	if a.currentCycle == nil {
		return
	}

	cycle := a.currentCycle
	lastPhase := &cycle.Phases[len(cycle.Phases)-1]

	// Check if phase has changed
	if detection.Phase != lastPhase.Phase {
		// End current phase
		lastPhase.EndTime = detection.Timestamp
		lastPhase.EndLevel = detection.Normalized
		lastPhase.DurationMs = lastPhase.EndTime.Sub(lastPhase.StartTime).Milliseconds()
		lastPhase.Average = (lastPhase.StartLevel + lastPhase.EndLevel) / 2

		// Start new phase
		newPhase := ArousalPhaseData{
			Phase:      detection.Phase,
			StartTime:  detection.Timestamp,
			StartLevel: detection.Normalized,
			EndLevel:   detection.Normalized,
			PeakLevel:  detection.Normalized,
			Average:    detection.Normalized,
		}

		cycle.Phases = append(cycle.Phases, newPhase)

		// Update cycle peak
		if cycle.PeakLevel < detection.Normalized {
			cycle.PeakLevel = detection.Normalized
			cycle.PeakTime = detection.Timestamp
		}

		a.emitCyclePhaseChanged(*cycle, detection.Phase)
	}
}

// =============================================================================
// Prediction
// =============================================================================

// predictArousal makes predictions about future arousal
func (a *ArousalAnalyst) predictArousal(normalized float64, trend ArousalTrend) []ArousalPrediction {
	predictions := make([]ArousalPrediction, 0)

	// Simple linear prediction
	currentTime := time.Now()

	// Predict next 10 seconds
	var slope float64
	switch trend {
	case TrendIncreasingFast:
		slope = 0.1
	case TrendIncreasing:
		slope = 0.05
	case TrendDecreasingFast:
		slope = -0.1
	case TrendDecreasing:
		slope = -0.05
	default:
		slope = 0
	}

	// Predict 5 seconds ahead
	predictedLevel := normalized + slope*0.5
	if predictedLevel > 1.0 {
		predictedLevel = 1.0
	}
	if predictedLevel < 0.0 {
		predictedLevel = 0.0
	}

	prediction := ArousalPrediction{
		Timestamp:      currentTime,
		PredictedTime:  currentTime.Add(5 * time.Second),
		PredictedLevel: a.classifyArousalLevel(predictedLevel),
		PredictedValue: predictedLevel,
		Confidence:     0.7,
		RiskOfOrgasm:   0,
		RiskOfDrop:     0,
	}

	// Calculate risk of orgasm
	if slope > 0 && normalized > 0.8 {
		timeToPeak := (1.0 - normalized) / slope
		if timeToPeak > 0 && timeToPeak < 30 {
			prediction.TimeToPeakMs = int64(timeToPeak * 1000)
			prediction.RiskOfOrgasm = math.Min(timeToPeak/10.0, 1.0)
		}
	}

	// Calculate risk of drop
	if slope < 0 && normalized > 0.3 {
		timeToRecovery := (normalized - 0.3) / -slope
		if timeToRecovery > 0 && timeToRecovery < 30 {
			prediction.TimeToDropMs = int64(timeToRecovery * 1000)
			prediction.RiskOfDrop = math.Min(timeToRecovery/15.0, 1.0)
		}
	}

	predictions = append(predictions, prediction)

	// Predict 10 seconds ahead
	predictedLevel10 := normalized + slope*1.0
	if predictedLevel10 > 1.0 {
		predictedLevel10 = 1.0
	}
	if predictedLevel10 < 0.0 {
		predictedLevel10 = 0.0
	}

	prediction10 := ArousalPrediction{
		Timestamp:      currentTime,
		PredictedTime:  currentTime.Add(10 * time.Second),
		PredictedLevel: a.classifyArousalLevel(predictedLevel10),
		PredictedValue: predictedLevel10,
		Confidence:     0.6,
	}

	predictions = append(predictions, prediction10)

	a.lastPredictions = predictions

	return predictions
}

// =============================================================================
// Pattern Detection
// =============================================================================

// detectPatterns detects arousal patterns
func (a *ArousalAnalyst) detectPatterns() []ArousalPattern {
	// This is a simplified pattern detection
	// In a real implementation, this would use more sophisticated algorithms

	patterns := make([]ArousalPattern, 0)

	// Check for rising pattern
	if a.currentTrend == TrendIncreasing || a.currentTrend == TrendIncreasingFast {
		if a.currentArousalLevel == ArousalLevelModerate || a.currentArousalLevel == ArousalLevelHigh {
			pattern := ArousalPattern{
				ID:            "pattern_rising_" + a.generatePatternID(),
				Name:          "Rising Arousal",
				Description:   "Arousal is rising steadily",
				Type:          "rising",
				Matches:       1,
				LastMatchTime: time.Now(),
				Confidence:    0.8,
			}
			patterns = append(patterns, pattern)
		}
	}

	// Check for plateau pattern
	if a.currentState == ArousalStatePlateauing {
		pattern := ArousalPattern{
			ID:            "pattern_plateau_" + a.generatePatternID(),
			Name:          "Plateau",
			Description:   "Arousal has reached a plateau",
			Type:          "plateau",
			Matches:       1,
			LastMatchTime: time.Now(),
			Confidence:    0.9,
		}
		patterns = append(patterns, pattern)
	}

	// Check for edging pattern
	if a.currentArousalLevel >= ArousalLevelVeryHigh && a.currentTrend == TrendDecreasing {
		pattern := ArousalPattern{
			ID:            "pattern_edging_" + a.generatePatternID(),
			Name:          "Edging",
			Description:   "Arousal is dropping from a high level",
			Type:          "edging",
			Matches:       1,
			LastMatchTime: time.Now(),
			Confidence:    0.85,
		}
		patterns = append(patterns, pattern)
	}

	return patterns
}

// =============================================================================
// Statistics Management
// =============================================================================

// updateStatistics updates the statistics
func (a *ArousalAnalyst) updateStatistics(detection ArousalDetection) {
	a.stats.TotalMeasurements++

	// Update level distribution
	a.stats.LevelDistribution[string(detection.ArousalLevel)]++

	// Update phase distribution
	a.stats.PhaseDistribution[string(detection.Phase)]++

	// Update time
	if a.stats.FirstMeasurementTime.IsZero() {
		a.stats.FirstMeasurementTime = detection.Timestamp
	}
	a.stats.LastMeasurementTime = detection.Timestamp

	// Update peak and lowest
	if detection.Normalized > a.stats.PeakLevel {
		a.stats.PeakLevel = detection.Normalized
	}
	if a.stats.LowestLevel == 0 || detection.Normalized < a.stats.LowestLevel {
		a.stats.LowestLevel = detection.Normalized
	}

	// Update average
	if a.stats.TotalMeasurements > 0 {
		a.stats.AverageLevel = (a.stats.AverageLevel*float64(a.stats.TotalMeasurements-1) + detection.Normalized) / float64(a.stats.TotalMeasurements)
	}

	// Update cycle statistics
	if detection.CycleID != "" {
		for i := range a.cycleHistory {
			if a.cycleHistory[i].ID == detection.CycleID {
				cycle := &a.cycleHistory[i]
				cycle.DurationMs = detection.Timestamp.Sub(cycle.StartTime).Milliseconds()

				if cycle.PeakLevel < detection.Normalized {
					cycle.PeakLevel = detection.Normalized
					cycle.PeakTime = detection.Timestamp
				}

				// Calculate average
				if len(cycle.Phases) > 0 {
					var sum float64
					for _, phase := range cycle.Phases {
						sum += phase.Average
					}
					cycle.AverageLevel = sum / float64(len(cycle.Phases))
				}
				break
			}
		}
	}
}

// =============================================================================
// State Accessors
// =============================================================================

// GetCurrentLevel returns the current arousal level (0.0-1.0)
func (a *ArousalAnalyst) GetCurrentLevel() float64 {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentLevel
}

// GetCurrentArousalLevel returns the current arousal level
func (a *ArousalAnalyst) GetCurrentArousalLevel() ArousalLevel {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentArousalLevel
}

// GetCurrentState returns the current arousal state
func (a *ArousalAnalyst) GetCurrentState() ArousalState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentState
}

// GetCurrentPhase returns the current arousal phase
func (a *ArousalAnalyst) GetCurrentPhase() ArousalPhase {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentPhase
}

// GetCurrentTrend returns the current arousal trend
func (a *ArousalAnalyst) GetCurrentTrend() ArousalTrend {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentTrend
}

// GetCurrentMetrics returns the current metrics
func (a *ArousalAnalyst) GetCurrentMetrics() []ArousalMetric {
	a.mu.RLock()
	defer a.mu.RUnlock()

	metrics := make([]ArousalMetric, len(a.metrics))
	copy(metrics, a.metrics)
	return metrics
}

// GetLastDetection returns the last detection
func (a *ArousalAnalyst) GetLastDetection() *ArousalDetection {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if len(a.detectionHistory) == 0 {
		return nil
	}

	detection := a.detectionHistory[len(a.detectionHistory)-1]
	return &detection
}

// GetDetectionHistory returns the detection history
func (a *ArousalAnalyst) GetDetectionHistory(limit int) []ArousalDetection {
	a.mu.RLock()
	defer a.mu.RUnlock()

	history := make([]ArousalDetection, 0)
	start := 0
	if limit > 0 && len(a.detectionHistory) > limit {
		start = len(a.detectionHistory) - limit
	}

	for i := start; i < len(a.detectionHistory); i++ {
		history = append(history, a.detectionHistory[i])
	}

	return history
}

// GetCurrentCycle returns the current cycle
func (a *ArousalAnalyst) GetCurrentCycle() *ArousalCycle {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.currentCycle == nil {
		return nil
	}

	cycle := *a.currentCycle
	return &cycle
}

// GetCycleHistory returns the cycle history
func (a *ArousalAnalyst) GetCycleHistory(limit int) []ArousalCycle {
	a.mu.RLock()
	defer a.mu.RUnlock()

	history := make([]ArousalCycle, 0)
	start := 0
	if limit > 0 && len(a.cycleHistory) > limit {
		start = len(a.cycleHistory) - limit
	}

	for i := start; i < len(a.cycleHistory); i++ {
		history = append(history, a.cycleHistory[i])
	}

	return history
}

// GetStatistics returns the arousal statistics
func (a *ArousalAnalyst) GetStatistics() ArousalStatistics {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.stats
}

// GetPredictions returns the last predictions
func (a *ArousalAnalyst) GetPredictions() []ArousalPrediction {
	a.mu.RLock()
	defer a.mu.RUnlock()

	predictions := make([]ArousalPrediction, len(a.lastPredictions))
	copy(predictions, a.lastPredictions)
	return predictions
}

// GetThresholds returns all thresholds
func (a *ArousalAnalyst) GetThresholds() map[string]ArousalThreshold {
	a.mu.RLock()
	defer a.mu.RUnlock()

	thresholds := make(map[string]ArousalThreshold)
	for id, threshold := range a.thresholds {
		thresholds[id] = threshold
	}
	return thresholds
}

// =============================================================================
// Event Emission
// =============================================================================

func (a *ArousalAnalyst) emitArousalDetected(detection ArousalDetection) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("arousal_detected", a.GetID()).
		WithPayload(detection)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitEdgeDetected(detection ArousalDetection) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageEdgeDetected, a.GetID()).
		WithPayload(detection)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitOrgasmDetected(detection ArousalDetection) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageOrgasmDetected, a.GetID()).
		WithPayload(detection)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitThresholdCrossed(id string, threshold ArousalThreshold, value float64, crossedUp bool) {
	if a.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"thresholdId": id,
		"threshold":   threshold,
		"value":       value,
		"crossedUp":   crossedUp,
	}

	msg := core.NewAgentMessage("arousal_threshold_crossed", a.GetID()).
		WithPayload(payload)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitCycleStarted(cycle ArousalCycle) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("arousal_cycle_started", a.GetID()).
		WithPayload(cycle)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitCycleEnded(cycle ArousalCycle) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("arousal_cycle_ended", a.GetID()).
		WithPayload(cycle)

	a.GetMessageBus().Broadcast(msg)
}

func (a *ArousalAnalyst) emitCyclePhaseChanged(cycle ArousalCycle, newPhase ArousalPhase) {
	if a.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"cycle":    cycle,
		"newPhase": newPhase,
	}

	msg := core.NewAgentMessage("arousal_cycle_phase_changed", a.GetID()).
		WithPayload(payload)

	a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Message Handlers
// =============================================================================

func (a *ArousalAnalyst) setupMessageHandlers() {
	// Handle sensor data
	a.OnMessage("sensor_heart_rate", func(msg *core.AgentMessage) {
		var data struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.processHeartRateData(data.Value)
		}
	})

	a.OnMessage("sensor_breathing", func(msg *core.AgentMessage) {
		var data struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.processBreathingData(data.Value)
		}
	})

	a.OnMessage("sensor_motion", func(msg *core.AgentMessage) {
		var data struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.processMotionData(data.Value)
		}
	})

	a.OnMessage("sensor_temperature", func(msg *core.AgentMessage) {
		var data struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.processTemperatureData(data.Value)
		}
	})

	a.OnMessage("sensor_pressure", func(msg *core.AgentMessage) {
		var data struct {
			Value float64 `json:"value"`
			Unit  string  `json:"unit"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.processPressureData(data.Value)
		}
	})

	// Handle game events
	a.OnMessage(core.MessageGameStarted, func(msg *core.AgentMessage) {
		var data struct {
			GameID    string `json:"gameId"`
			SessionID string `json:"sessionId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.config.GameID = data.GameID
			a.config.SessionID = data.SessionID

			// Reset statistics for new game
			if a.config.TrackStatistics {
				a.stats = ArousalStatistics{
					LevelDistribution: make(map[string]int),
					PhaseDistribution: make(map[string]int),
				}
			}

			a.LogInfo(fmt.Sprintf("Game started: %s, %s", data.GameID, data.SessionID))
		}
	})

	a.OnMessage(core.MessageGameEnded, func(msg *core.AgentMessage) {
		// Clear game context
		a.config.GameID = ""
		a.config.SessionID = ""

		a.LogInfo("Game ended")
	})

	// Handle ping
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, a.GetID())
		a.SendMessage(pong)
	})
}

// processHeartRateData processes heart rate data
func (a *ArousalAnalyst) processHeartRateData(value float64) {
	// Normalize heart rate (40-220 bpm)
	normalized := a.normalizeValue(value, 40, 220)

	metric := ArousalMetric{
		Name:       "heart_rate",
		Value:      value,
		Unit:       "bpm",
		Min:        40,
		Max:        220,
		Normalized: normalized,
		Weight:     a.config.HeartRateWeight,
		Timestamp:  time.Now(),
		Source:     SourceHeartRate,
		Confidence: 1.0,
	}

	a.mu.Lock()
	a.metrics = append(a.metrics, metric)
	a.mu.Unlock()

	// Trigger analysis
	a.analyze()
}

// processBreathingData processes breathing data
func (a *ArousalAnalyst) processBreathingData(value float64) {
	// Normalize breathing rate (8-60 bpm)
	normalized := a.normalizeValue(value, 8, 60)

	metric := ArousalMetric{
		Name:       "breathing_rate",
		Value:      value,
		Unit:       "bpm",
		Min:        8,
		Max:        60,
		Normalized: normalized,
		Weight:     a.config.BreathingWeight,
		Timestamp:  time.Now(),
		Source:     SourceBreathing,
		Confidence: 1.0,
	}

	a.mu.Lock()
	a.metrics = append(a.metrics, metric)
	a.mu.Unlock()

	// Trigger analysis
	a.analyze()
}

// processMotionData processes motion data
func (a *ArousalAnalyst) processMotionData(value float64) {
	// Normalize motion (0-100 mm)
	normalized := a.normalizeValue(value, 0, 100)

	metric := ArousalMetric{
		Name:       "motion",
		Value:      value,
		Unit:       "mm",
		Min:        0,
		Max:        100,
		Normalized: normalized,
		Weight:     a.config.MotionWeight,
		Timestamp:  time.Now(),
		Source:     SourceMotion,
		Confidence: 1.0,
	}

	a.mu.Lock()
	a.metrics = append(a.metrics, metric)
	a.mu.Unlock()

	// Trigger analysis
	a.analyze()
}

// processTemperatureData processes temperature data
func (a *ArousalAnalyst) processTemperatureData(value float64) {
	// Normalize temperature (35-42 C)
	normalized := a.normalizeValue(value, 35, 42)

	metric := ArousalMetric{
		Name:       "temperature",
		Value:      value,
		Unit:       "C",
		Min:        35,
		Max:        42,
		Normalized: normalized,
		Weight:     a.config.TemperatureWeight,
		Timestamp:  time.Now(),
		Source:     SourceTemperature,
		Confidence: 1.0,
	}

	a.mu.Lock()
	a.metrics = append(a.metrics, metric)
	a.mu.Unlock()

	// Trigger analysis
	a.analyze()
}

// processPressureData processes pressure data
func (a *ArousalAnalyst) processPressureData(value float64) {
	// Normalize pressure (0-1000 hPa)
	normalized := a.normalizeValue(value, 0, 1000)

	metric := ArousalMetric{
		Name:       "pressure",
		Value:      value,
		Unit:       "hPa",
		Min:        0,
		Max:        1000,
		Normalized: normalized,
		Weight:     a.config.PressureWeight,
		Timestamp:  time.Now(),
		Source:     SourcePressure,
		Confidence: 1.0,
	}

	a.mu.Lock()
	a.metrics = append(a.metrics, metric)
	a.mu.Unlock()

	// Trigger analysis
	a.analyze()
}

// =============================================================================
// Helper Functions
// =============================================================================

func (a *ArousalAnalyst) generateDetectionID() string {
	a.detectionCounter++
	return fmt.Sprintf("arousal_det_%s_%d", a.GetID(), a.detectionCounter)
}

func (a *ArousalAnalyst) generateCycleID() string {
	a.cycleCounter++
	return fmt.Sprintf("arousal_cycle_%s_%d", a.GetID(), a.cycleCounter)
}

func (a *ArousalAnalyst) generatePatternID() string {
	a.patternCounter++
	return fmt.Sprintf("%d", a.patternCounter)
}

// removeDuplicates removes duplicate sources
func removeDuplicates(sources []ArousalSource) []ArousalSource {
	unique := make(map[string]bool)
	result := make([]ArousalSource, 0)

	for _, source := range sources {
		if !unique[string(source)] {
			unique[string(source)] = true
			result = append(result, source)
		}
	}

	return result
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (a *ArousalAnalyst) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageEdgeDetected,
			core.MessageOrgasmDetected,
			core.MessageGameStarted,
			core.MessageGameEnded,
			core.MessagePing,
			core.MessagePong,
			"sensor_heart_rate",
			"sensor_breathing",
			"sensor_motion",
			"sensor_temperature",
			"sensor_pressure",
			"arousal_detected",
			"arousal_threshold_crossed",
			"arousal_cycle_started",
			"arousal_cycle_ended",
			"arousal_cycle_phase_changed",
		},
		ProvidedServices: []string{
			"arousal_analysis",
			"arousal_detection",
			"edge_detection",
			"orgasm_prediction",
			"arousal_cycle_tracking",
			"arousal_pattern_detection",
			"arousal_trend_analysis",
			"sensor_fusion",
		},
		RequiredServices: []string{},
		Dependencies:     []string{},
		IsSingleton:      true,
	}
}

// =============================================================================
// Utility Functions
// =============================================================================

// Prevent unused import warnings
var _ = log.Println
var _ = json.Marshal
var _ = rand.Seed

func init() {
	rand.Seed(time.Now().UnixNano())
}

// IsCrossingEdge is a helper to check if arousal level is crossing edge threshold
func (al ArousalLevel) IsCrossingEdge(newLevel ArousalLevel) bool {
	// Check if crossing from below to above edge threshold
	currentIndex := getArousalLevelIndex(al)
	newIndex := getArousalLevelIndex(newLevel)

	// Edge threshold is VeryHigh, which is index 5, and which begins at a
	// normalised 0.85 - the same number as the default EdgeDetectionThreshold.
	// This said 4, which is ArousalLevelHigh and begins at 0.75, so the helper
	// disagreed both with its own comment and with the threshold.
	edgeIndex := 5

	return currentIndex < edgeIndex && newIndex >= edgeIndex
}

func getArousalLevelIndex(al ArousalLevel) int {
	switch al {
	case ArousalLevelNone:
		return 0
	case ArousalLevelMinimal:
		return 1
	case ArousalLevelLow:
		return 2
	case ArousalLevelModerate:
		return 3
	case ArousalLevelHigh:
		return 4
	case ArousalLevelVeryHigh:
		return 5
	case ArousalLevelExtreme:
		return 6
	case ArousalLevelPeak:
		return 7
	case ArousalLevelRecovery:
		return -1
	case ArousalLevelPlateau:
		return -2
	default:
		return 0
	}
}

// SensorsWired reports whether this analyst has any sensor input at all.
//
// With none, it does not report an error or a bad reading: readSensorsLocked
// collects nothing, calculateArousalLevel returns (0, 0, 0), and no edge or
// orgasm is ever detected. It fails silent, so a starved analyst is
// indistinguishable from a calm session, and the feature simply does not
// exist while the agent reports healthy.
//
// In production SetSensorCallbacks was called nowhere — every caller was a
// test. This is how that becomes visible rather than invisible.
func (a *ArousalAnalyst) SensorsWired() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.readHeartRateSensor != nil ||
		a.readBreathingSensor != nil ||
		a.readMotionSensor != nil ||
		a.readTemperatureSensor != nil ||
		a.readPressureSensor != nil ||
		a.readGenericSensor != nil
}
