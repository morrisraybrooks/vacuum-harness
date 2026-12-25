// Package fluid provides fluid and ejaculation detection and analysis
package fluid

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// DetectionMethod represents the method of fluid detection
type DetectionMethod string

const (
	MethodVisual      DetectionMethod = "visual"
	MethodWeight      DetectionMethod = "weight"
	MethodCapacitive  DetectionMethod = "capacitive"
	MethodResistive   DetectionMethod = "resistive"
	MethodUltrasonic  DetectionMethod = "ultrasonic"
	MethodTemperature DetectionMethod = "temperature"
	MethodCamera      DetectionMethod = "camera"
	MethodCombined    DetectionMethod = "combined"
	MethodManual      DetectionMethod = "manual"
)

// DetectionSource represents the source of detection
type DetectionSource string

const (
	SourceSensor     DetectionSource = "sensor"
	SourceUserReport DetectionSource = "user_report"
	SourceInference  DetectionSource = "inference"
	SourceManual     DetectionSource = "manual"
	SourcePattern    DetectionSource = "pattern"
)

// FluidType represents the type of fluid detected
type FluidType string

const (
	FluidUnknown  FluidType = "unknown"
	FluidNone     FluidType = "none"
	FluidPrecum   FluidType = "precum"
	FluidSemen    FluidType = "semen"
	FluidSaliva   FluidType = "saliva"
	FluidLube     FluidType = "lube"
	FluidSweat    FluidType = "sweat"
	FluidMultiple FluidType = "multiple"
)

// FluidState represents the current fluid state
type FluidState string

const (
	FluidStateClean  FluidState = "clean"
	FluidStateMoist  FluidState = "moist"
	FluidStateWet    FluidState = "wet"
	FluidStateSoaked FluidState = "soaked"
	FluidStateDrying FluidState = "drying"
	FluidStateSticky FluidState = "sticky"
)

// VolumeUnit represents volume units
type VolumeUnit string

const (
	UnitMilliliters VolumeUnit = "ml"
	UnitTeaspoons   VolumeUnit = "tsp"
	UnitTablespoons VolumeUnit = "tbsp"
	UnitCups        VolumeUnit = "cup"
)

// DetectionConfidence represents detection confidence levels
type DetectionConfidence float64

const (
	ConfidenceVeryLow  DetectionConfidence = 0.1
	ConfidenceLow      DetectionConfidence = 0.3
	ConfidenceMedium   DetectionConfidence = 0.5
	ConfidenceHigh     DetectionConfidence = 0.7
	ConfidenceVeryHigh DetectionConfidence = 0.9
)

// OrgasmType represents the type of orgasm detected
type OrgasmType string

const (
	OrgasmDry      OrgasmType = "dry"
	OrgasmNormal   OrgasmType = "normal"
	OrgasmWet      OrgasmType = "wet"
	OrgasmRuin     OrgasmType = "ruin"
	OrgasmMultiple OrgasmType = "multiple"
	OrgasmEdging   OrgasmType = "edging"
)

// OrgasmIntensity represents orgasm intensity
type OrgasmIntensity string

const (
	IntensityWeak    OrgasmIntensity = "weak"
	IntensityNormal  OrgasmIntensity = "normal"
	IntensityStrong  OrgasmIntensity = "strong"
	IntensityViolent OrgasmIntensity = "violent"
)

// =============================================================================
// Detection Structures
// =============================================================================

// SensorReading represents a reading from a fluid sensor
type SensorReading struct {
	Timestamp time.Time `json:"timestamp"`

	// Weight sensor data
	WeightGrams float64 `json:"weightGrams"`
	WeightDelta float64 `json:"weightDelta"`

	// Capacitive sensor data
	Capacitance      float64 `json:"capacitance"`
	CapacitanceDelta float64 `json:"capacitanceDelta"`

	// Temperature data
	TemperatureC     float64 `json:"temperatureC"`
	TemperatureDelta float64 `json:"temperatureDelta"`

	// Ultrasound data
	DistanceMm         float64 `json:"distanceMm"`
	ReflectionStrength float64 `json:"reflectionStrength"`

	// Camera/vision data
	FluidPixelCount      int     `json:"fluidPixelCount"`
	FluidAreaMm2         float64 `json:"fluidAreaMm2"`
	FluidCoveragePercent float64 `json:"fluidCoveragePercent"`

	// Resistive data
	Resistance      float64 `json:"resistance"`
	ResistanceDelta float64 `json:"resistanceDelta"`

	// Sensor metadata
	SensorID   string `json:"sensorId"`
	Calibrated bool   `json:"calibrated"`
	IsValid    bool   `json:"isValid"`
	Error      string `json:"error,omitempty"`
}

// FluidDetection represents a single fluid detection event
type FluidDetection struct {
	ID                string              `json:"id"`
	Timestamp         time.Time           `json:"timestamp"`
	Source            DetectionSource     `json:"source"`
	Method            DetectionMethod     `json:"method"`
	Type              FluidType           `json:"type"`
	VolumeMl          float64             `json:"volumeMl"`
	VolumeEstimateMin float64             `json:"volumeEstimateMin"`
	VolumeEstimateMax float64             `json:"volumeEstimateMax"`
	Unit              VolumeUnit          `json:"unit"`
	Confidence        DetectionConfidence `json:"confidence"`
	State             FluidState          `json:"state"`
	SensorID          string              `json:"sensorId"`
	Location          string              `json:"location"`

	// Additional analysis
	Consistency  string  `json:"consistency"`
	Color        string  `json:"color"`
	Texture      string  `json:"texture"`
	Smell        string  `json:"smell"`
	TemperatureC float64 `json:"temperatureC"`

	// Context
	GameID    string `json:"gameId"`
	SessionID string `json:"sessionId"`
	IsOrgasm  bool   `json:"isOrgasm"`

	// Metadata
	Notes                    string  `json:"notes"`
	Processed                bool    `json:"processed"`
	Verified                 bool    `json:"verified"`
	FalsePositiveProbability float64 `json:"falsePositiveProbability"`
}

// OrgasmDetection represents an orgasm detection event
type OrgasmDetection struct {
	ID                string              `json:"id"`
	Timestamp         time.Time           `json:"timestamp"`
	Source            DetectionSource     `json:"source"`
	Method            DetectionMethod     `json:"method"`
	OrgasmType        OrgasmType          `json:"orgasmType"`
	Intensity         OrgasmIntensity     `json:"intensity"`
	VolumeMl          float64             `json:"volumeMl"`
	VolumeEstimateMin float64             `json:"volumeEstimateMin"`
	VolumeEstimateMax float64             `json:"volumeEstimateMax"`
	Confidence        DetectionConfidence `json:"confidence"`
	DurationMs        int64               `json:"durationMs"`
	PeakTime          time.Time           `json:"peakTime"`

	// Physical indicators
	MotionPattern string  `json:"motionPattern"`
	NoiseLevel    float64 `json:"noiseLevel"`
	BreathingRate float64 `json:"breathingRate"`
	HeartRate     float64 `json:"heartRate"`
	MuscleTension float64 `json:"muscleTension"`

	// Fluid details
	FluidType       FluidType `json:"fluidType"`
	FluidDetections []string  `json:"fluidDetections"`
	IsRuin          bool      `json:"isRuin"`

	// Context
	GameID     string `json:"gameId"`
	SessionID  string `json:"sessionId"`
	WasAllowed bool   `json:"wasAllowed"`
	Trigger    string `json:"trigger"`

	// Metadata
	Notes     string `json:"notes"`
	Processed bool   `json:"processed"`
	Verified  bool   `json:"verified"`
}

// WetSpot represents a detected wet spot
type WetSpot struct {
	ID         string              `json:"id"`
	Timestamp  time.Time           `json:"timestamp"`
	SizeMm2    float64             `json:"sizeMm2"`
	SizeClass  string              `json:"sizeClass"` // small, medium, large, huge
	Location   string              `json:"location"`
	FluidType  FluidType           `json:"fluidType"`
	VolumeMl   float64             `json:"volumeMl"`
	Shape      string              `json:"shape"`  // circular, oval, irregular
	Spread     float64             `json:"spread"` // spread factor
	Confidence DetectionConfidence `json:"confidence"`

	// Detection details
	DetectionMethod DetectionMethod `json:"detectionMethod"`
	SensorID        string          `json:"sensorId"`

	// Context
	GameID    string `json:"gameId"`
	SessionID string `json:"sessionId"`
	IsNew     bool   `json:"isNew"`

	// Analysis
	IsOrgasmSpot bool `json:"isOrgasmSpot"`
	IsPrecumSpot bool `json:"isPrecumSpot"`
	IsMixedSpot  bool `json:"isMixedSpot"`

	// Metadata
	Notes string `json:"notes"`
}

// FluidAccumulation represents accumulated fluid over time
type FluidAccumulation struct {
	SessionID string    `json:"sessionId"`
	StartTime time.Time `json:"startTime"`
	EndTime   time.Time `json:"endTime"`

	TotalVolumeMl   float64 `json:"totalVolumeMl"`
	TotalDetections int     `json:"totalDetections"`

	VolumesByType map[string]float64 `json:"volumesByType"`
	CountsByType  map[string]int     `json:"countsByType"`

	TotalWetSpots    int `json:"totalWetSpots"`
	TotalOrgasmCount int `json:"totalOrgasmCount"`

	AverageVolumeMl  float64 `json:"averageVolumeMl"`
	LargestVolumeMl  float64 `json:"largestVolumeMl"`
	LargestDetection string  `json:"largestDetection"`

	TotalDurationMs int64   `json:"totalDurationMs"`
	VolumePerMinute float64 `json:"volumePerMinute"`
}

// FluidStatistics represents fluid detection statistics
type FluidStatistics struct {
	TotalDetections       int     `json:"totalDetections"`
	TotalVolumeMl         float64 `json:"totalVolumeMl"`
	TotalWetSpots         int     `json:"totalWetSpots"`
	TotalOrgasmDetections int     `json:"totalOrgasmDetections"`
	TotalFalsePositives   int     `json:"totalFalsePositives"`
	TotalTruePositives    int     `json:"totalTruePositives"`

	AverageVolumeMl   float64 `json:"averageVolumeMl"`
	AverageConfidence float64 `json:"averageConfidence"`
	AverageDurationMs int64   `json:"averageDurationMs"`

	LargestDetectionVolume  float64 `json:"largestDetectionVolume"`
	SmallestDetectionVolume float64 `json:"smallestDetectionVolume"`

	DetectionsByType   map[string]int `json:"detectionsByType"`
	DetectionsBySource map[string]int `json:"detectionsBySource"`
	DetectionsByMethod map[string]int `json:"detectionsByMethod"`

	OrgasmByType      map[string]int `json:"orgasmByType"`
	OrgasmByIntensity map[string]int `json:"orgasmByIntensity"`

	FirstDetectionTime time.Time `json:"firstDetectionTime"`
	LastDetectionTime  time.Time `json:"lastDetectionTime"`

	Last24hDetections  int     `json:"last24hDetections"`
	Last24hVolumeMl    float64 `json:"last24hVolumeMl"`
	Last24hOrgasmCount int     `json:"last24hOrgasmCount"`
}

// =============================================================================
// Configuration
// =============================================================================

// FluidConfig holds configuration for the FluidAnalyst
type FluidConfig struct {
	// Sensor configuration
	SensorCalibrationEnabled bool `json:"sensorCalibrationEnabled"`
	SensorPollingRateMs      int  `json:"sensorPollingRateMs"`

	// Detection thresholds
	WeightThresholdGrams  float64 `json:"weightThresholdGrams"`
	CapacitanceThreshold  float64 `json:"capacitanceThreshold"`
	TemperatureThresholdC float64 `json:"temperatureThresholdC"`
	VolumeThresholdMl     float64 `json:"volumeThresholdMl"`

	// Volume estimation
	UseWeightForVolume      bool `json:"useWeightForVolume"`
	UseCapacitanceForVolume bool `json:"useCapacitanceForVolume"`
	UseCameraForVolume      bool `json:"useCameraForVolume"`
	UseCombinedEstimation   bool `json:"useCombinedEstimation"`

	// Sensitivity
	Sensitivity        float64 `json:"sensitivity"` // 0.0 to 1.0
	MinConfidence      float64 `json:"minConfidence"`
	FalsePositiveCheck bool    `json:"falsePositiveCheck"`

	// Orgasm detection
	EnableOrgasmDetection bool    `json:"enableOrgasmDetection"`
	OrgasmCooldownSeconds int     `json:"orgasmCooldownSeconds"`
	OrgasmMinConfidence   float64 `json:"orgasmMinConfidence"`

	// Wet spot detection
	EnableWetSpotDetection  bool    `json:"enableWetSpotDetection"`
	WetSpotAreaThresholdMm2 float64 `json:"wetSpotAreaThresholdMm2"`
	WetSpotTracking         bool    `json:"wetSpotTracking"`

	// Behavior
	NotifyOnDetection bool `json:"notifyOnDetection"`
	AutoLogDetections bool `json:"autoLogDetections"`
	TrackStatistics   bool `json:"trackStatistics"`

	// Defaults
	DefaultSessionDurationMs int64   `json:"defaultSessionDurationMs"`
	DefaultMaxVolumeMl       float64 `json:"defaultMaxVolumeMl"`

	// Hardware
	SensorIDs          []string `json:"sensorIds"`
	PrimarySensorID    string   `json:"primarySensorId"`
	EnableSensorFusion bool     `json:"enableSensorFusion"`
}

// DefaultFluidConfig returns a default configuration
func DefaultFluidConfig() FluidConfig {
	return FluidConfig{
		SensorCalibrationEnabled: true,
		SensorPollingRateMs:      100,

		WeightThresholdGrams:  0.5,
		CapacitanceThreshold:  0.1,
		TemperatureThresholdC: 0.5,
		VolumeThresholdMl:     0.1,

		UseWeightForVolume:      true,
		UseCapacitanceForVolume: true,
		UseCameraForVolume:      false,
		UseCombinedEstimation:   true,

		Sensitivity:        0.8,
		MinConfidence:      0.6,
		FalsePositiveCheck: true,

		EnableOrgasmDetection: true,
		OrgasmCooldownSeconds: 60,
		OrgasmMinConfidence:   0.75,

		EnableWetSpotDetection:  true,
		WetSpotAreaThresholdMm2: 50.0,
		WetSpotTracking:         true,

		NotifyOnDetection: true,
		AutoLogDetections: true,
		TrackStatistics:   true,

		DefaultSessionDurationMs: 3600000, // 1 hour
		DefaultMaxVolumeMl:       100.0,

		EnableSensorFusion: true,
	}
}

// =============================================================================
// Fluid Analyst Agent
// =============================================================================

// FluidAnalyst analyzes fluid and detects ejaculations
type FluidAnalyst struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config FluidConfig

	// State
	isActive bool

	// stopPolling closes when the agent stops, so the sensor-polling
	// goroutine exits. Without it the loop ran forever: Stop set isActive
	// false and the goroutine kept ticking and reading it, which is both a
	// leak and the data race the race detector found.
	stopPolling     chan struct{}
	isCalibrating   bool
	lastCalibration time.Time

	// Sensor data
	lastReading SensorReading
	history     []SensorReading

	// Detection tracking
	lastDetection  *FluidDetection
	lastOrgasm     *OrgasmDetection
	lastOrgasmTime time.Time
	cooldownEnd    time.Time

	// Wet spot tracking
	wetSpots       map[string]WetSpot
	activeWetSpots map[string]WetSpot

	// Accumulation tracking
	currentAccumulation *FluidAccumulation

	// Statistics
	stats FluidStatistics

	// Sensor callbacks (to be set by integration)
	readWeightSensor      func(sensorID string) (float64, error)
	readCapacitiveSensor  func(sensorID string) (float64, error)
	readTemperatureSensor func(sensorID string) (float64, error)
	readUltrasonicSensor  func(sensorID string) (float64, float64, error)

	// Counters
	detectionCounter int
	wetsSpotCounter  int
	orgasmCounter    int
}

// NewFluidAnalyst creates a new FluidAnalyst
func NewFluidAnalyst() *FluidAnalyst {
	agent := &FluidAnalyst{
		BaseAgent: core.NewBaseAgent(
			"fluid_analyst",
			"Fluid Analyst",
			"Detects and analyzes fluid events including ejaculations and wet spots",
		),
		config:         DefaultFluidConfig(),
		isActive:       false,
		history:        make([]SensorReading, 0),
		wetSpots:       make(map[string]WetSpot),
		activeWetSpots: make(map[string]WetSpot),
		stats: FluidStatistics{
			DetectionsByType:   make(map[string]int),
			DetectionsBySource: make(map[string]int),
			DetectionsByMethod: make(map[string]int),
			OrgasmByType:       make(map[string]int),
			OrgasmByIntensity:  make(map[string]int),
		},
		lastOrgasmTime: time.Now().Add(-time.Hour),
	}

	// Set agent properties
	config := agent.GetConfig()
	config.Priority = core.AgentPriorityHigh
	config.Enabled = true
	config.AutoStart = true
	agent.SetConfig(config)

	return agent
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (a *FluidAnalyst) Initialize(config core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(config); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = false
	a.isCalibrating = false
	a.history = make([]SensorReading, 0)
	a.wetSpots = make(map[string]WetSpot)
	a.activeWetSpots = make(map[string]WetSpot)
	a.currentAccumulation = nil

	// Initialize accumulation
	a.startNewAccumulation()

	// Set up message handlers
	a.setupMessageHandlers()

	// Start polling sensors if enabled
	if a.config.SensorPollingRateMs > 0 {
		a.stopPolling = make(chan struct{})
		go a.startSensorPolling(a.stopPolling)
	}

	a.LogInfo("FluidAnalyst initialized")
	return nil
}

// Start starts the agent
func (a *FluidAnalyst) Start() error {
	if err := a.BaseAgent.Start(); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = true

	// Restart polling if a previous Stop shut it down, so Start/Stop/Start
	// leaves a working agent rather than a silent one.
	if a.stopPolling == nil && a.config.SensorPollingRateMs > 0 {
		a.stopPolling = make(chan struct{})
		go a.startSensorPolling(a.stopPolling)
	}

	// Start session
	a.startNewAccumulation()

	a.LogInfo("FluidAnalyst started - fluid detection active")
	return nil
}

// Stop stops the agent
func (a *FluidAnalyst) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = false

	// Stop the polling goroutine, once.
	if a.stopPolling != nil {
		close(a.stopPolling)
		a.stopPolling = nil
	}

	// Clear wet spots
	a.wetSpots = make(map[string]WetSpot)
	a.activeWetSpots = make(map[string]WetSpot)

	// End current accumulation
	if a.currentAccumulation != nil {
		a.currentAccumulation.EndTime = time.Now()
	}

	return a.BaseAgent.Stop()
}

// Pause pauses the agent
func (a *FluidAnalyst) Pause() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = false
	a.LogInfo("FluidAnalyst paused")
	return a.BaseAgent.Pause()
}

// Resume resumes the agent
func (a *FluidAnalyst) Resume() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.isActive = true
	a.LogInfo("FluidAnalyst resumed")
	return a.BaseAgent.Resume()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (a *FluidAnalyst) SetConfig(config core.AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.BaseAgent.SetConfig(config)
}

// SetFluidConfig sets the fluid-specific configuration
func (a *FluidAnalyst) SetFluidConfig(config FluidConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.config = config
	a.LogInfo("Fluid configuration updated")
}

// =============================================================================
// Hardware Integration
// =============================================================================

// SetSensorCallbacks sets the sensor callback functions
func (a *FluidAnalyst) SetSensorCallbacks(
	weightFunc func(sensorID string) (float64, error),
	capacitiveFunc func(sensorID string) (float64, error),
	tempFunc func(sensorID string) (float64, error),
	ultrasonicFunc func(sensorID string) (float64, float64, error),
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.readWeightSensor = weightFunc
	a.readCapacitiveSensor = capacitiveFunc
	a.readTemperatureSensor = tempFunc
	a.readUltrasonicSensor = ultrasonicFunc

	a.LogInfo("Sensor callbacks set")
}

// =============================================================================
// Sensor Operations
// =============================================================================

// ReadSensor reads from a sensor
func (a *FluidAnalyst) ReadSensor(sensorID string) (SensorReading, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	reading := SensorReading{
		Timestamp:  time.Now(),
		SensorID:   sensorID,
		Calibrated: true,
		IsValid:    true,
	}

	// Collected rather than concatenated: appending "; "+err to an empty
	// string left the message starting with a separator.
	var readErrs []string

	// Read weight
	if a.readWeightSensor != nil {
		weight, err := a.readWeightSensor(sensorID)
		if err != nil {
			reading.IsValid = false
			readErrs = append(readErrs, err.Error())
		} else {
			reading.WeightGrams = weight
			if len(a.history) > 0 {
				reading.WeightDelta = weight - a.history[len(a.history)-1].WeightGrams
			}
		}
	}

	// Read capacitive
	if a.readCapacitiveSensor != nil {
		cap, err := a.readCapacitiveSensor(sensorID)
		if err != nil {
			reading.IsValid = false
			readErrs = append(readErrs, err.Error())
		} else {
			reading.Capacitance = cap
			if len(a.history) > 0 {
				reading.CapacitanceDelta = cap - a.history[len(a.history)-1].Capacitance
			}
		}
	}

	// Read temperature
	if a.readTemperatureSensor != nil {
		temp, err := a.readTemperatureSensor(sensorID)
		if err != nil {
			reading.IsValid = false
			readErrs = append(readErrs, err.Error())
		} else {
			reading.TemperatureC = temp
			if len(a.history) > 0 {
				reading.TemperatureDelta = temp - a.history[len(a.history)-1].TemperatureC
			}
		}
	}

	// Read ultrasonic
	if a.readUltrasonicSensor != nil {
		distance, strength, err := a.readUltrasonicSensor(sensorID)
		if err != nil {
			reading.IsValid = false
			readErrs = append(readErrs, err.Error())
		} else {
			reading.DistanceMm = distance
			reading.ReflectionStrength = strength
		}
	}

	// No sensor wired at all is not a zero reading: it is no reading. Left
	// as IsValid with every field zero, nothing downstream could tell "the
	// sensors read nothing" from "no sensors are connected".
	if a.readWeightSensor == nil && a.readCapacitiveSensor == nil &&
		a.readTemperatureSensor == nil && a.readUltrasonicSensor == nil {
		reading.IsValid = false
		readErrs = append(readErrs, "no sensor callbacks are wired")
	}

	reading.Error = strings.Join(readErrs, "; ")

	// Store reading
	a.lastReading = reading
	a.history = append(a.history, reading)

	// Keep history size reasonable
	if len(a.history) > 1000 {
		a.history = a.history[len(a.history)-1000:]
	}

	return reading, nil
}

// ReadAllSensors reads from all sensors
func (a *FluidAnalyst) ReadAllSensors() ([]SensorReading, error) {
	readings := make([]SensorReading, 0)

	for _, sensorID := range a.config.SensorIDs {
		reading, err := a.ReadSensor(sensorID)
		if err != nil {
			return nil, err
		}
		readings = append(readings, reading)
	}

	return readings, nil
}

// CalibrateSensors calibrates all sensors
func (a *FluidAnalyst) CalibrateSensors() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.isCalibrating = true
	a.lastCalibration = time.Now()

	// Clear history
	a.history = make([]SensorReading, 0)

	// Perform calibration (placeholder)
	time.Sleep(500 * time.Millisecond)

	a.isCalibrating = false
	a.LogInfo("Sensor calibration completed")

	return nil
}

// =============================================================================
// Sensor Polling
// =============================================================================

func (a *FluidAnalyst) startSensorPolling(stop <-chan struct{}) {
	a.mu.RLock()
	rate := a.config.SensorPollingRateMs
	a.mu.RUnlock()
	if rate <= 0 {
		rate = 100
	}

	ticker := time.NewTicker(time.Duration(rate) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			a.pollSensors()
		}
	}
}

func (a *FluidAnalyst) pollSensors() {
	// Read under the lock: Stop writes this field, and reading it bare was a
	// data race.
	a.mu.RLock()
	active := a.isActive
	a.mu.RUnlock()
	if !active {
		return
	}

	// Read from all sensors
	readings, err := a.ReadAllSensors()
	if err != nil {
		a.LogError(fmt.Sprintf("Error reading sensors: %v", err))
		return
	}

	// Analyze each reading
	for _, reading := range readings {
		a.analyzeReading(reading)
	}
}

// =============================================================================
// Detection
// =============================================================================

// DetectFluid detects fluid from sensor readings
func (a *FluidAnalyst) DetectFluid(readings []SensorReading) []FluidDetection {
	a.mu.Lock()
	defer a.mu.Unlock()

	detections := make([]FluidDetection, 0)

	for _, reading := range readings {
		if detection := a.detectFluidFromReading(reading); detection != (FluidDetection{}) {
			detections = append(detections, detection)
		}
	}

	return detections
}

// detectFluidFromReading detects fluid from a single reading
func (a *FluidAnalyst) detectFluidFromReading(reading SensorReading) FluidDetection {
	// Check if we're in cooldown
	if time.Now().Before(a.cooldownEnd) {
		return FluidDetection{}
	}

	// Check weight threshold
	if a.config.UseWeightForVolume && reading.WeightDelta >= a.config.WeightThresholdGrams {
		volumeMl := a.estimateVolumeFromWeight(reading.WeightDelta)
		if volumeMl >= a.config.VolumeThresholdMl {
			return a.createFluidDetection(reading, MethodWeight, volumeMl)
		}
	}

	// Check capacitance threshold
	if a.config.UseCapacitanceForVolume && reading.CapacitanceDelta >= a.config.CapacitanceThreshold {
		volumeMl := a.estimateVolumeFromCapacitance(reading.CapacitanceDelta)
		if volumeMl >= a.config.VolumeThresholdMl {
			return a.createFluidDetection(reading, MethodCapacitive, volumeMl)
		}
	}

	// TEMPERATURE CORROBORATES; IT DOES NOT TRIGGER.
	//
	// This branch used to say "Temperature alone doesn't indicate fluid, but
	// combined with others it helps" and then return a fluid detection from
	// temperature alone — the code contradicting its own comment. Body heat,
	// a warm room, or a hand resting on the cup all clear a 0.5 C delta, and
	// a detection now carries real consequences, so a false positive is not
	// merely a wrong number.
	//
	// Warmth counts only when another sensor also moved past its own
	// threshold. Those sensors' volume estimates fell short above, which is
	// why this is reached at all: too little to call on its own, plus
	// warmth, is more than either alone.
	if reading.TemperatureDelta >= a.config.TemperatureThresholdC {
		corroborated := (a.config.UseWeightForVolume &&
			reading.WeightDelta >= a.config.WeightThresholdGrams) ||
			(a.config.UseCapacitanceForVolume &&
				reading.CapacitanceDelta >= a.config.CapacitanceThreshold)

		if corroborated {
			return a.createFluidDetection(reading, MethodTemperature, 0)
		}
	}

	// No detection
	return FluidDetection{}
}

// createFluidDetection creates a fluid detection from a reading
func (a *FluidAnalyst) createFluidDetection(reading SensorReading, method DetectionMethod, volumeMl float64) FluidDetection {
	detection := FluidDetection{
		ID:                a.generateDetectionID(),
		Timestamp:         time.Now(),
		Source:            SourceSensor,
		Method:            method,
		Type:              a.classifyFluid(reading, volumeMl),
		VolumeMl:          volumeMl,
		VolumeEstimateMin: volumeMl * 0.8,
		VolumeEstimateMax: volumeMl * 1.2,
		Unit:              UnitMilliliters,
		Confidence:        a.calculateConfidence(reading, volumeMl),
		State:             a.classifyState(volumeMl),
		SensorID:          reading.SensorID,
		Location:          a.getSensorLocation(reading.SensorID),
		TemperatureC:      reading.TemperatureC,
		GameID:            a.GetConfig().GameID,
		SessionID:         a.GetConfig().SessionID,
		Processed:         false,
		Verified:          false,
	}

	// Detect if this is an orgasm
	if volumeMl >= 1.0 && a.config.EnableOrgasmDetection {
		if orgasm := a.detectOrgasmLocked(detection); orgasm.ID != "" {
			detection.IsOrgasm = true
			// Emit orgasm detection
			a.emitOrgasmDetected(orgasm)
		}
	}

	// Update statistics
	a.updateDetectionStats(detection)

	// Store as last detection
	a.lastDetection = &detection

	// Add to accumulation
	a.addToAccumulation(detection)

	// Detect wet spot
	if a.config.EnableWetSpotDetection && volumeMl >= 0.5 {
		wetsPot := a.detectWetSpot(detection)
		if wetsPot.ID != "" {
			// Add to active wet spots
			a.activeWetSpots[wetsPot.ID] = wetsPot
			a.emitWetSpotDetected(wetsPot)
		}
	}

	// Emit detection event
	a.emitFluidDetected(detection)

	return detection
}

// DetectOrgasm detects an orgasm event
func (a *FluidAnalyst) DetectOrgasm(detection FluidDetection) OrgasmDetection {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.detectOrgasmLocked(detection)
}

// detectOrgasmLocked is DetectOrgasm with the lock already held.
//
// It exists because DetectFluid holds a.mu for the whole pass and reaches
// this through createFluidDetection. sync.RWMutex is not reentrant, so the
// public method calling itself from under the lock deadlocked the agent on
// any detection big enough to look like an orgasm — which the default config
// makes reachable with a weight change of about a gram.
func (a *FluidAnalyst) detectOrgasmLocked(detection FluidDetection) OrgasmDetection {
	// Check cooldown
	if time.Now().Before(a.cooldownEnd) {
		return OrgasmDetection{}
	}

	// Determine orgasm type
	orgasmType := a.classifyOrgasmType(detection)
	intensity := a.classifyOrgasmIntensity(detection.VolumeMl)

	// Create orgasm detection
	orgasm := OrgasmDetection{
		ID:                a.generateOrgasmID(),
		Timestamp:         time.Now(),
		Source:            detection.Source,
		Method:            detection.Method,
		OrgasmType:        orgasmType,
		Intensity:         intensity,
		VolumeMl:          detection.VolumeMl,
		VolumeEstimateMin: detection.VolumeEstimateMin,
		VolumeEstimateMax: detection.VolumeEstimateMax,
		Confidence:        detection.Confidence,
		DurationMs:        a.estimateOrgasmDuration(detection),
		PeakTime:          time.Now(),
		FluidType:         detection.Type,
		FluidDetections:   []string{detection.ID},
		GameID:            detection.GameID,
		SessionID:         detection.SessionID,
		WasAllowed:        false, // Default to false
		Trigger:           a.determineTrigger(detection),
		Processed:         false,
		Verified:          false,
	}

	// Set cooldown
	a.cooldownEnd = time.Now().Add(time.Duration(a.config.OrgasmCooldownSeconds) * time.Second)
	a.lastOrgasmTime = time.Now()
	a.lastOrgasm = &orgasm

	// Update statistics
	a.stats.TotalOrgasmDetections++
	a.stats.OrgasmByType[string(orgasmType)]++
	a.stats.OrgasmByIntensity[string(intensity)]++

	// Emit event
	a.emitOrgasmDetected(orgasm)

	return orgasm
}

// analyzeReading analyzes a sensor reading
func (a *FluidAnalyst) analyzeReading(reading SensorReading) {
	// Skip if not active. Read under the lock: Stop writes this field, and a
	// bare read here raced the polling goroutine.
	a.mu.RLock()
	active := a.isActive
	a.mu.RUnlock()
	if !active {
		return
	}

	// Skip if calibrating
	if a.isCalibrating {
		return
	}

	// Detect fluid
	detection := a.detectFluidFromReading(reading)
	if detection != (FluidDetection{}) {
		// Process detection
		a.processDetection(detection)
	}

	// Check for wet spots
	if a.config.EnableWetSpotDetection {
		a.checkForWetSpots(reading)
	}

	// Check for orgasm (independent of fluid detection)
	if a.config.EnableOrgasmDetection {
		if orgasm := a.detectOrgasmFromMotion(reading); orgasm.ID != "" {
			a.emitOrgasmDetected(orgasm)
		}
	}
}

// processDetection processes a fluid detection
func (a *FluidAnalyst) processDetection(detection FluidDetection) {
	// Classify fluid type
	detection.Type = a.classifyFluid(a.lastReading, detection.VolumeMl)

	// Classify state
	detection.State = a.classifyState(detection.VolumeMl)

	// Mark as processed
	detection.Processed = true

	// Log detection
	if a.config.AutoLogDetections {
		a.LogInfo(fmt.Sprintf("Fluid detected: %.2fml %s (confidence: %.1f%%)",
			detection.VolumeMl, detection.Type, detection.Confidence*100))
	}

	// Add to history
	a.history = append(a.history, a.lastReading)
}

// =============================================================================
// Wet Spot Detection
// =============================================================================

// detectWetSpot detects a wet spot from fluid detection
func (a *FluidAnalyst) detectWetSpot(detection FluidDetection) WetSpot {
	wetsPot := WetSpot{
		ID:              a.generateWetSpotID(),
		Timestamp:       time.Now(),
		SizeMm2:         a.estimateWetSpotSize(detection.VolumeMl),
		SizeClass:       a.classifyWetSpotSize(detection.VolumeMl),
		Location:        detection.Location,
		FluidType:       detection.Type,
		VolumeMl:        detection.VolumeMl,
		Shape:           "circular", // Default, can be improved with camera
		Spread:          a.estimateSpread(detection.VolumeMl),
		Confidence:      detection.Confidence,
		DetectionMethod: detection.Method,
		SensorID:        detection.SensorID,
		GameID:          detection.GameID,
		SessionID:       detection.SessionID,
		IsNew:           true,
		IsOrgasmSpot:    detection.IsOrgasm,
		IsPrecumSpot:    detection.Type == FluidPrecum,
		IsMixedSpot:     detection.Type == FluidMultiple,
	}

	// Store wet spot
	a.wetSpots[wetsPot.ID] = wetsPot
	a.wetsSpotCounter++

	// Update statistics
	a.stats.TotalWetSpots++

	return wetsPot
}

// checkForWetSpots checks for wet spots from sensor reading
func (a *FluidAnalyst) checkForWetSpots(reading SensorReading) {
	// Use camera data if available
	if reading.FluidPixelCount > 0 && reading.FluidAreaMm2 >= a.config.WetSpotAreaThresholdMm2 {
		wetsPot := WetSpot{
			ID:              a.generateWetSpotID(),
			Timestamp:       time.Now(),
			SizeMm2:         reading.FluidAreaMm2,
			SizeClass:       a.classifyWetSpotSizeByArea(reading.FluidAreaMm2),
			Location:        a.getSensorLocation(reading.SensorID),
			FluidType:       FluidUnknown,
			VolumeMl:        a.estimateVolumeFromArea(reading.FluidAreaMm2),
			Shape:           a.determineShape(reading),
			Spread:          reading.FluidCoveragePercent,
			Confidence:      DetectionConfidence(a.config.Sensitivity),
			DetectionMethod: MethodCamera,
			SensorID:        reading.SensorID,
			GameID:          a.GetConfig().GameID,
			SessionID:       a.GetConfig().SessionID,
			IsNew:           true,
		}

		a.wetSpots[wetsPot.ID] = wetsPot
		a.activeWetSpots[wetsPot.ID] = wetsPot
		a.wetsSpotCounter++
		a.stats.TotalWetSpots++

		a.emitWetSpotDetected(wetsPot)
	}
}

// =============================================================================
// Accumulation Tracking
// =============================================================================

// startNewAccumulation starts a new fluid accumulation tracking
func (a *FluidAnalyst) startNewAccumulation() {
	gameID := a.GetConfig().GameID
	if gameID == "" {
		gameID = fmt.Sprintf("session_%d", time.Now().Unix())
	}

	a.currentAccumulation = &FluidAccumulation{
		SessionID:        gameID,
		StartTime:        time.Now(),
		VolumesByType:    make(map[string]float64),
		CountsByType:     make(map[string]int),
		TotalWetSpots:    0,
		TotalOrgasmCount: 0,
	}

	a.LogInfo(fmt.Sprintf("Started new fluid accumulation for session: %s", gameID))
}

// addToAccumulation adds a detection to the current accumulation
func (a *FluidAnalyst) addToAccumulation(detection FluidDetection) {
	if a.currentAccumulation == nil {
		a.startNewAccumulation()
	}

	accum := a.currentAccumulation

	// Update totals
	accum.TotalVolumeMl += detection.VolumeMl
	accum.TotalDetections++

	// Update by type
	accum.VolumesByType[string(detection.Type)] += detection.VolumeMl
	accum.CountsByType[string(detection.Type)]++

	// Update wet spots if this detection created one
	if detection.VolumeMl >= 0.5 {
		accum.TotalWetSpots++
	}

	// Update orgasm count
	if detection.IsOrgasm {
		accum.TotalOrgasmCount++
	}

	// Update largest
	if detection.VolumeMl > accum.LargestVolumeMl {
		accum.LargestVolumeMl = detection.VolumeMl
		accum.LargestDetection = detection.ID
	}

	// Update average
	if accum.TotalDetections > 0 {
		accum.AverageVolumeMl = accum.TotalVolumeMl / float64(accum.TotalDetections)
	}

	// Update duration
	accum.EndTime = time.Now()
	accum.TotalDurationMs = accum.EndTime.Sub(accum.StartTime).Milliseconds()

	if accum.TotalDurationMs > 0 {
		accum.VolumePerMinute = (accum.TotalVolumeMl / float64(accum.TotalDurationMs)) * 60000.0
	}
}

// EndAccumulation ends the current accumulation
func (a *FluidAnalyst) EndAccumulation() FluidAccumulation {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.currentAccumulation == nil {
		return FluidAccumulation{}
	}

	a.currentAccumulation.EndTime = time.Now()
	a.currentAccumulation.TotalDurationMs = a.currentAccumulation.EndTime.Sub(a.currentAccumulation.StartTime).Milliseconds()

	accum := *a.currentAccumulation
	a.currentAccumulation = nil

	return accum
}

// GetCurrentAccumulation returns the current accumulation
func (a *FluidAnalyst) GetCurrentAccumulation() *FluidAccumulation {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.currentAccumulation == nil {
		return nil
	}

	// Return a copy
	accum := *a.currentAccumulation
	return &accum
}

// =============================================================================
// Classification Methods
// =============================================================================

// classifyFluid classifies the fluid type
func (a *FluidAnalyst) classifyFluid(reading SensorReading, volumeMl float64) FluidType {
	// Small volumes (< 0.5ml) are likely precum
	if volumeMl < 0.5 {
		return FluidPrecum
	}

	// Medium volumes (0.5 - 2ml) could be various
	if volumeMl < 2.0 {
		// Check temperature - semen is slightly cooler than body temp
		if reading.TemperatureC > 36.5 && reading.TemperatureC < 37.5 {
			return FluidSemen
		}
		// Could be saliva
		if reading.TemperatureC > 36.0 {
			return FluidSaliva
		}
		return FluidPrecum
	}

	// Large volumes (2ml+) are likely semen
	if volumeMl >= 2.0 {
		return FluidSemen
	}

	return FluidUnknown
}

// classifyState classifies the fluid state
func (a *FluidAnalyst) classifyState(volumeMl float64) FluidState {
	if volumeMl < 0.1 {
		return FluidStateMoist
	}
	if volumeMl < 1.0 {
		return FluidStateWet
	}
	if volumeMl < 5.0 {
		return FluidStateSoaked
	}
	return FluidStateSoaked
}

// classifyOrgasmType classifies orgasm type
func (a *FluidAnalyst) classifyOrgasmType(detection FluidDetection) OrgasmType {
	// Determine based on fluid type
	switch detection.Type {
	case FluidSemen:
		if detection.VolumeMl >= 5.0 {
			return OrgasmWet
		}
		if detection.VolumeMl >= 1.0 {
			return OrgasmNormal
		}
		return OrgasmDry
	case FluidPrecum:
		return OrgasmEdging
	case FluidMultiple:
		return OrgasmRuin
	default:
		return OrgasmNormal
	}
}

// classifyOrgasmIntensity classifies orgasm intensity
func (a *FluidAnalyst) classifyOrgasmIntensity(volumeMl float64) OrgasmIntensity {
	if volumeMl < 0.5 {
		return IntensityWeak
	}
	if volumeMl < 2.0 {
		return IntensityNormal
	}
	if volumeMl < 5.0 {
		return IntensityStrong
	}
	return IntensityViolent
}

// classifyWetSpotSize classifies wet spot size
func (a *FluidAnalyst) classifyWetSpotSize(volumeMl float64) string {
	// Based on volume
	if volumeMl < 0.5 {
		return "small"
	}
	if volumeMl < 2.0 {
		return "medium"
	}
	if volumeMl < 5.0 {
		return "large"
	}
	return "huge"
}

// classifyWetSpotSizeByArea classifies wet spot size by area
func (a *FluidAnalyst) classifyWetSpotSizeByArea(areaMm2 float64) string {
	if areaMm2 < 100 {
		return "small"
	}
	if areaMm2 < 500 {
		return "medium"
	}
	if areaMm2 < 2000 {
		return "large"
	}
	return "huge"
}

// determineShape determines the shape of a wet spot
func (a *FluidAnalyst) determineShape(reading SensorReading) string {
	// Default to circular
	if reading.FluidCoveragePercent > 80 {
		return "circular"
	}
	if reading.FluidCoveragePercent > 50 {
		return "oval"
	}
	return "irregular"
}

// determineTrigger determines the trigger for orgasm
func (a *FluidAnalyst) determineTrigger(detection FluidDetection) string {
	// This would be more sophisticated with motion analysis
	// For now, just return based on detection method
	switch detection.Method {
	case MethodWeight:
		return "weight_change"
	case MethodCapacitive:
		return "fluid_contact"
	case MethodCamera:
		return "visual_detection"
	default:
		return "sensor"
	}
}

// =============================================================================
// Estimation Methods
// =============================================================================

// estimateVolumeFromWeight estimates volume from weight change (assuming ~1g/ml for water-based fluids)
func (a *FluidAnalyst) estimateVolumeFromWeight(weightDelta float64) float64 {
	// Fluid density is approximately 1g/ml
	// But account for sensor calibration
	return weightDelta * 0.95
}

// estimateVolumeFromCapacitance estimates volume from capacitance change
func (a *FluidAnalyst) estimateVolumeFromCapacitance(capDelta float64) float64 {
	// Capacitance is proportional to fluid amount
	// Calibration factor based on sensor type
	return capDelta * 10.0
}

// estimateVolumeFromArea estimates volume from area (for camera-based detection)
func (a *FluidAnalyst) estimateVolumeFromArea(areaMm2 float64) float64 {
	// Assume 0.01ml per mm2 for a thin layer
	// This is a rough estimate
	return areaMm2 * 0.01
}

// estimateWetSpotSize estimates wet spot size from volume
func (a *FluidAnalyst) estimateWetSpotSize(volumeMl float64) float64 {
	// Assume circular spot, 1mm deep
	// Volume = area * depth
	// area = volume / depth
	depthMm := 1.0
	return volumeMl * 1000.0 / depthMm // Convert ml to mm3
}

// estimateSpread estimates how much the fluid has spread
func (a *FluidAnalyst) estimateSpread(volumeMl float64) float64 {
	// Higher volume means more spread
	return math.Min(volumeMl*0.5, 100.0)
}

// estimateOrgasmDuration estimates orgasm duration from volume
func (a *FluidAnalyst) estimateOrgasmDuration(detection FluidDetection) int64 {
	// Longer duration for larger volumes
	baseDuration := int64(3000) // 3 seconds
	volumeFactor := int64(detection.VolumeMl * 1000)

	return baseDuration + volumeFactor
}

// calculateConfidence calculates detection confidence
func (a *FluidAnalyst) calculateConfidence(reading SensorReading, volumeMl float64) DetectionConfidence {
	confidence := 0.0

	// Weight sensor confidence
	if reading.WeightDelta >= a.config.WeightThresholdGrams {
		confidence += 0.4
	}

	// Capacitance sensor confidence
	if reading.CapacitanceDelta >= a.config.CapacitanceThreshold {
		confidence += 0.3
	}

	// Temperature confidence
	if reading.TemperatureDelta >= a.config.TemperatureThresholdC {
		confidence += 0.1
	}

	// Volume confidence
	if volumeMl >= a.config.VolumeThresholdMl {
		confidence += 0.2
	}

	// Clamp and scale by sensitivity
	confidence = math.Min(confidence, 1.0)
	confidence *= a.config.Sensitivity

	return DetectionConfidence(confidence)
}

// detectOrgasmFromMotion detects orgasm from motion patterns
func (a *FluidAnalyst) detectOrgasmFromMotion(reading SensorReading) OrgasmDetection {
	// This is a placeholder for motion-based orgasm detection
	// Would integrate with motion analysis system

	// Check if we're in cooldown
	if time.Now().Before(a.cooldownEnd) {
		return OrgasmDetection{}
	}

	// Simple heuristic: rapid weight change + motion = possible orgasm
	if reading.WeightDelta > 1.0 && reading.CapacitanceDelta > 0.5 {
		return OrgasmDetection{
			ID:         a.generateOrgasmID(),
			Timestamp:  time.Now(),
			Source:     SourceInference,
			Method:     MethodCombined,
			OrgasmType: OrgasmNormal,
			Intensity:  IntensityNormal,
			VolumeMl:   0, // Will be filled by fluid detection
			Confidence: 0.7,
			DurationMs: 5000,
			PeakTime:   time.Now(),
			GameID:     a.GetConfig().GameID,
			SessionID:  a.GetConfig().SessionID,
			WasAllowed: false,
			Trigger:    "motion_analysis",
		}
	}

	return OrgasmDetection{}
}

// =============================================================================
// State Accessors
// =============================================================================

// IsActive returns true if the analyst is active
func (a *FluidAnalyst) IsActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.isActive
}

// IsCalibrating returns true if calibrating
func (a *FluidAnalyst) IsCalibrating() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.isCalibrating
}

// GetLastDetection returns the last detection
func (a *FluidAnalyst) GetLastDetection() *FluidDetection {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.lastDetection
}

// GetLastOrgasm returns the last orgasm detection
func (a *FluidAnalyst) GetLastOrgasm() *OrgasmDetection {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.lastOrgasm
}

// GetLastReading returns the last sensor reading
func (a *FluidAnalyst) GetLastReading() SensorReading {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.lastReading
}

// GetWetSpots returns all wet spots
func (a *FluidAnalyst) GetWetSpots() map[string]WetSpot {
	a.mu.RLock()
	defer a.mu.RUnlock()

	wetSpots := make(map[string]WetSpot)
	for id, spot := range a.wetSpots {
		wetSpots[id] = spot
	}
	return wetSpots
}

// GetActiveWetSpots returns active wet spots
func (a *FluidAnalyst) GetActiveWetSpots() map[string]WetSpot {
	a.mu.RLock()
	defer a.mu.RUnlock()

	wetSpots := make(map[string]WetSpot)
	for id, spot := range a.activeWetSpots {
		wetSpots[id] = spot
	}
	return wetSpots
}

// GetStatistics returns fluid statistics
func (a *FluidAnalyst) GetStatistics() FluidStatistics {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.stats
}

// =============================================================================
// Statistics Updates
// =============================================================================

func (a *FluidAnalyst) updateDetectionStats(detection FluidDetection) {
	a.stats.TotalDetections++
	a.stats.TotalVolumeMl += detection.VolumeMl

	a.stats.DetectionsByType[string(detection.Type)]++
	a.stats.DetectionsBySource[string(detection.Source)]++
	a.stats.DetectionsByMethod[string(detection.Method)]++

	a.stats.AverageVolumeMl = a.stats.TotalVolumeMl / float64(a.stats.TotalDetections)
	a.stats.AverageConfidence += float64(detection.Confidence)

	if detection.ID != "" && (a.stats.FirstDetectionTime.IsZero() || detection.Timestamp.Before(a.stats.FirstDetectionTime)) {
		a.stats.FirstDetectionTime = detection.Timestamp
	}

	if detection.Timestamp.After(a.stats.LastDetectionTime) {
		a.stats.LastDetectionTime = detection.Timestamp
	}

	// Update largest/smallest
	if detection.VolumeMl > a.stats.LargestDetectionVolume {
		a.stats.LargestDetectionVolume = detection.VolumeMl
	}
	if a.stats.SmallestDetectionVolume == 0 || detection.VolumeMl < a.stats.SmallestDetectionVolume {
		a.stats.SmallestDetectionVolume = detection.VolumeMl
	}
}

// =============================================================================
// Manual Detection Methods
// =============================================================================

// ReportFluidDetection reports a manual fluid detection
func (a *FluidAnalyst) ReportFluidDetection(volumeMl float64, fluidType FluidType, notes string) FluidDetection {
	a.mu.Lock()
	defer a.mu.Unlock()

	detection := FluidDetection{
		ID:                a.generateDetectionID(),
		Timestamp:         time.Now(),
		Source:            SourceUserReport,
		Method:            MethodManual,
		Type:              fluidType,
		VolumeMl:          volumeMl,
		VolumeEstimateMin: volumeMl,
		VolumeEstimateMax: volumeMl,
		Unit:              UnitMilliliters,
		Confidence:        1.0, // User report has high confidence
		State:             a.classifyState(volumeMl),
		SensorID:          "manual",
		Location:          "user_reported",
		GameID:            a.GetConfig().GameID,
		SessionID:         a.GetConfig().SessionID,
		Notes:             notes,
		Processed:         true,
		Verified:          false,
	}

	// Add to history
	a.lastDetection = &detection
	a.history = append(a.history, a.lastReading)

	// Update statistics
	a.updateDetectionStats(detection)

	// Add to accumulation
	a.addToAccumulation(detection)

	// Emit event
	a.emitFluidDetected(detection)

	return detection
}

// ReportOrgasm reports a manual orgasm detection
func (a *FluidAnalyst) ReportOrgasm(orgasmType OrgasmType, intensity OrgasmIntensity, volumeMl float64, notes string) OrgasmDetection {
	a.mu.Lock()
	defer a.mu.Unlock()

	orgasm := OrgasmDetection{
		ID:                a.generateOrgasmID(),
		Timestamp:         time.Now(),
		Source:            SourceUserReport,
		Method:            MethodManual,
		OrgasmType:        orgasmType,
		Intensity:         intensity,
		VolumeMl:          volumeMl,
		VolumeEstimateMin: volumeMl,
		VolumeEstimateMax: volumeMl,
		Confidence:        1.0,
		DurationMs:        a.estimateOrgasmDuration(FluidDetection{VolumeMl: volumeMl}),
		PeakTime:          time.Now(),
		FluidType:         a.classifyFluid(a.lastReading, volumeMl),
		GameID:            a.GetConfig().GameID,
		SessionID:         a.GetConfig().SessionID,
		WasAllowed:        false,
		Trigger:           "user_report",
		Notes:             notes,
		Processed:         true,
		Verified:          false,
	}

	// Set cooldown
	a.cooldownEnd = time.Now().Add(time.Duration(a.config.OrgasmCooldownSeconds) * time.Second)
	a.lastOrgasmTime = time.Now()
	a.lastOrgasm = &orgasm

	// Update statistics
	a.stats.TotalOrgasmDetections++
	a.stats.OrgasmByType[string(orgasmType)]++
	a.stats.OrgasmByIntensity[string(intensity)]++

	// Emit event
	a.emitOrgasmDetected(orgasm)

	return orgasm
}

// =============================================================================
// Event Emission
// =============================================================================

func (a *FluidAnalyst) emitFluidDetected(detection FluidDetection) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageFluidDetected, a.GetID()).
		WithPayload(detection)

	a.GetMessageBus().Broadcast(msg)
}

func (a *FluidAnalyst) emitOrgasmDetected(orgasm OrgasmDetection) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageOrgasmDetected, a.GetID()).
		WithPayload(orgasm)

	a.GetMessageBus().Broadcast(msg)

	// Also send wet spot detection if there's fluid
	if orgasm.VolumeMl > 0 {
		wetsPot := a.detectWetSpot(FluidDetection{
			VolumeMl: orgasm.VolumeMl,
			Type:     orgasm.FluidType,
		})
		if wetsPot.ID != "" {
			a.emitWetSpotDetected(wetsPot)
		}
	}
}

func (a *FluidAnalyst) emitWetSpotDetected(wetsPot WetSpot) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("wet_spot_detected", a.GetID()).
		WithPayload(wetsPot)

	a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Message Handlers
// =============================================================================

func (a *FluidAnalyst) setupMessageHandlers() {
	// Handle sensor data
	a.OnMessage("sensor_reading", func(msg *core.AgentMessage) {
		var reading SensorReading

		if err := msg.GetPayload(&reading); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse sensor reading: %v", err))
			return
		}

		a.analyzeReading(reading)
	})

	// Handle game events
	a.OnMessage(core.MessageGameStarted, func(msg *core.AgentMessage) {
		var data struct {
			GameID    string `json:"gameId"`
			SessionID string `json:"sessionId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.startNewAccumulation()
			if data.SessionID != "" {
				a.currentAccumulation.SessionID = data.SessionID
			}
			if data.GameID != "" {
				a.currentAccumulation.SessionID = data.GameID
			}
			a.LogInfo(fmt.Sprintf("Game started: %s, %s", data.GameID, data.SessionID))
		}
	})

	a.OnMessage(core.MessageGameEnded, func(msg *core.AgentMessage) {
		accum := a.EndAccumulation()
		if accum.SessionID != "" {
			a.LogInfo(fmt.Sprintf("Game ended. Total fluid: %.2fml, %d detections, %d wet spots",
				accum.TotalVolumeMl, accum.TotalDetections, accum.TotalWetSpots))
		}
	})

	// Handle calibration request
	a.OnMessage("calibrate_sensors", func(msg *core.AgentMessage) {
		go func() {
			if err := a.CalibrateSensors(); err != nil {
				a.LogError(fmt.Sprintf("Calibration failed: %v", err))
			} else {
				a.LogInfo("Sensor calibration completed")
			}
		}()
	})

	// Handle fluid detection report
	a.OnMessage("report_fluid", func(msg *core.AgentMessage) {
		var data struct {
			VolumeMl float64 `json:"volumeMl"`
			Type     string  `json:"type"`
			Notes    string  `json:"notes"`
		}

		if err := msg.GetPayload(&data); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse fluid report: %v", err))
			return
		}

		fluidType := FluidType(data.Type)
		if fluidType == FluidType("") {
			fluidType = FluidUnknown
		}

		a.ReportFluidDetection(data.VolumeMl, fluidType, data.Notes)
	})

	// Handle orgasm report
	a.OnMessage("report_orgasm", func(msg *core.AgentMessage) {
		var data struct {
			Type      string  `json:"type"`
			Intensity string  `json:"intensity"`
			VolumeMl  float64 `json:"volumeMl"`
			Notes     string  `json:"notes"`
		}

		if err := msg.GetPayload(&data); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse orgasm report: %v", err))
			return
		}

		orgasmType := OrgasmType(data.Type)
		if orgasmType == OrgasmType("") {
			orgasmType = OrgasmNormal
		}

		intensity := OrgasmIntensity(data.Intensity)
		if intensity == OrgasmIntensity("") {
			intensity = IntensityNormal
		}

		a.ReportOrgasm(orgasmType, intensity, data.VolumeMl, data.Notes)
	})

	// Handle ping
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, a.GetID())
		a.SendMessage(pong)
	})
}

// =============================================================================
// Helper Functions
// =============================================================================

func (a *FluidAnalyst) generateDetectionID() string {
	a.detectionCounter++
	return fmt.Sprintf("fd_%s_%d", a.GetID(), a.detectionCounter)
}

func (a *FluidAnalyst) generateOrgasmID() string {
	a.orgasmCounter++
	return fmt.Sprintf("orgasm_%s_%d", a.GetID(), a.orgasmCounter)
}

func (a *FluidAnalyst) generateWetSpotID() string {
	a.wetsSpotCounter++
	return fmt.Sprintf("ws_%s_%d", a.GetID(), a.wetsSpotCounter)
}

func (a *FluidAnalyst) getSensorLocation(sensorID string) string {
	// Map sensor IDs to locations
	switch sensorID {
	case "sensor_1", "primary":
		return "main_chamber"
	case "sensor_2":
		return "drain_area"
	case "sensor_3":
		return "entry_tube"
	case "sensor_4":
		return "external"
	default:
		return "unknown"
	}
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (a *FluidAnalyst) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageFluidDetected,
			core.MessageOrgasmDetected,
			core.MessageGameStarted,
			core.MessageGameEnded,
			"sensor_reading",
			"wet_spot_detected",
			"calibrate_sensors",
			"report_fluid",
			"report_orgasm",
			core.MessagePing,
			core.MessagePong,
		},
		ProvidedServices: []string{
			"fluid_detection",
			"orgasm_detection",
			"wet_spot_detection",
			"volume_estimation",
			"sensor_calibration",
			"fluid_tracking",
		},
		RequiredServices: []string{
			"sensor_reading",
		},
		Dependencies: []string{},
		IsSingleton:  true,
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

// SensorsWired reports whether this analyst has any sensor input at all.
//
// With none it reports no fluid forever, which is indistinguishable from a
// dry session. SetSensorCallbacks was called only from tests; see
// ArousalAnalyst.SensorsWired for the same defect.
func (a *FluidAnalyst) SensorsWired() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.readWeightSensor != nil ||
		a.readCapacitiveSensor != nil ||
		a.readTemperatureSensor != nil ||
		a.readUltrasonicSensor != nil
}
