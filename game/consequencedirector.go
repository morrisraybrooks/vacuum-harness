// Package game provides consequence management for the agent harness
package game

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// ConsequenceCategory represents the category of a consequence
type ConsequenceCategory string

const (
	CategoryReward     ConsequenceCategory = "reward"
	CategoryPunishment ConsequenceCategory = "punishment"
	CategoryWarning    ConsequenceCategory = "warning"
	CategoryNeutral    ConsequenceCategory = "neutral"
	CategorySystem     ConsequenceCategory = "system"
)

// ConsequenceType represents the type of consequence
type ConsequenceType string

const (
	TypeTensShock         ConsequenceType = "tens_shock"
	TypeIntensityIncrease ConsequenceType = "intensity_increase"
	TypeIntensityDecrease ConsequenceType = "intensity_decrease"
	TypeDenialExtension   ConsequenceType = "denial_extension"
	TypeDenialReduction   ConsequenceType = "denial_reduction"
	TypePleasureBurst     ConsequenceType = "pleasure_burst"
	TypeAudioWarning      ConsequenceType = "audio_warning"
	TypeAudioReward       ConsequenceType = "audio_reward"
	TypeVisualWarning     ConsequenceType = "visual_warning"
	TypeVisualReward      ConsequenceType = "visual_reward"
	TypeHapticPulse       ConsequenceType = "haptic_pulse"
	TypeHapticPattern     ConsequenceType = "haptic_pattern"
	TypeTimeBonus         ConsequenceType = "time_bonus"
	TypeTimePenalty       ConsequenceType = "time_penalty"
	TypePatternSwitch     ConsequenceType = "pattern_switch"
	TypePatternUnlock     ConsequenceType = "pattern_unlock"
	TypeGameUnlock        ConsequenceType = "game_unlock"
	TypeScoreBonus        ConsequenceType = "score_bonus"
	TypeScorePenalty      ConsequenceType = "score_penalty"
	TypeEdgeReward        ConsequenceType = "edge_reward"
	TypeEdgePenalty       ConsequenceType = "edge_penalty"
	TypeCustomAction      ConsequenceType = "custom"
)

// ConsequenceStyle represents the style of consequence delivery
type ConsequenceStyle string

const (
	StyleStrict        ConsequenceStyle = "strict"
	StyleLeniant       ConsequenceStyle = "lenient"
	StyleRandom        ConsequenceStyle = "random"
	StyleGradual       ConsequenceStyle = "gradual"
	StyleEscalating    ConsequenceStyle = "escalating"
	StylePsychological ConsequenceStyle = "psychological"
)

// ConsequenceSeverity represents the severity level
type ConsequenceSeverity string

const (
	SeverityVeryLow  ConsequenceSeverity = "very_low"
	SeverityLow      ConsequenceSeverity = "low"
	SeverityMedium   ConsequenceSeverity = "medium"
	SeverityHigh     ConsequenceSeverity = "high"
	SeverityVeryHigh ConsequenceSeverity = "very_high"
	SeverityCritical ConsequenceSeverity = "critical"
)

// ConsequenceAction represents an action that a consequence performs
type ConsequenceAction struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Type        ConsequenceType     `json:"type"`
	Category    ConsequenceCategory `json:"category"`

	// Configuration
	Intensity   float64 `json:"intensity"`
	DurationMs  int64   `json:"durationMs"`
	DelayMs     int64   `json:"delayMs"`
	RepeatCount int     `json:"repeatCount"`
	RepeatDelay int64   `json:"repeatDelay"`

	// Context
	RequiresHardware   bool    `json:"requiresHardware"`
	RequiresPermission bool    `json:"requiresPermission"`
	MinArousalLevel    float64 `json:"minArousalLevel"`
	MaxArousalLevel    float64 `json:"maxArousalLevel"`

	// Metadata
	Enabled     bool      `json:"enabled"`
	Probability float64   `json:"probability"`
	CooldownMs  int64     `json:"cooldownMs"`
	LastUsed    time.Time `json:"lastUsed"`
	UsageCount  int       `json:"usageCount"`

	// Execution
	OnExecute  func(context map[string]interface{}) bool `json:"-"`
	OnComplete func(context map[string]interface{})      `json:"-"`
}

// Consequence represents a consequence that can be triggered
type Consequence struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Category    ConsequenceCategory `json:"category"`
	Type        ConsequenceType     `json:"type"`
	Style       ConsequenceStyle    `json:"style"`
	Severity    ConsequenceSeverity `json:"severity"`

	// Configuration
	Intensity     float64 `json:"intensity"`
	DurationMs    int64   `json:"durationMs"`
	DelayMs       int64   `json:"delayMs"`
	CooldownMs    int64   `json:"cooldownMs"`
	MinCooldownMs int64   `json:"minCooldownMs"`
	MaxCooldownMs int64   `json:"maxCooldownMs"`

	// Actions (multiple actions can be part of a consequence)
	Actions             []ConsequenceAction `json:"actions"`
	ActionProbabilities []float64           `json:"actionProbabilities"`

	// Triggers
	Triggers           []string `json:"triggers"`
	TriggerProbability float64  `json:"triggerProbability"`

	// Context
	RequiresHardware   bool     `json:"requiresHardware"`
	RequiresPermission bool     `json:"requiresPermission"`
	GameTypes          []string `json:"gameTypes"`
	MinScore           float64  `json:"minScore"`
	MaxScore           float64  `json:"maxScore"`
	MinArousal         float64  `json:"minArousal"`
	MaxArousal         float64  `json:"maxArousal"`

	// Behavior
	AllowRepeat bool    `json:"allowRepeat"`
	MaxUses     int     `json:"maxUses"`
	UsageCount  int     `json:"usageCount"`
	Enabled     bool    `json:"enabled"`
	Probability float64 `json:"probability"`

	// State
	LastUsed      time.Time `json:"lastUsed"`
	NextAvailable time.Time `json:"nextAvailable"`
	IsActive      bool      `json:"isActive"`

	// Metadata
	Tags      []string  `json:"tags"`
	Author    string    `json:"author"`
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`

	// Execution context
	SessionID string                 `json:"sessionId"`
	GameID    string                 `json:"gameId"`
	Trigger   string                 `json:"trigger"`
	Context   map[string]interface{} `json:"context,omitempty"`
}

// ConsequenceResult represents the result of executing a consequence
type ConsequenceResult struct {
	ConsequenceID string                    `json:"consequenceId"`
	Success       bool                      `json:"success"`
	Message       string                    `json:"message"`
	Actions       []ConsequenceActionResult `json:"actions"`
	StartTime     time.Time                 `json:"startTime"`
	EndTime       time.Time                 `json:"endTime"`
	DurationMs    int64                     `json:"durationMs"`
	Error         string                    `json:"error,omitempty"`
}

// ConsequenceActionResult represents the result of executing a single action
type ConsequenceActionResult struct {
	ActionID   string          `json:"actionId"`
	ActionType ConsequenceType `json:"actionType"`
	Success    bool            `json:"success"`
	Message    string          `json:"message"`
	StartTime  time.Time       `json:"startTime"`
	EndTime    time.Time       `json:"endTime"`
	DurationMs int64           `json:"durationMs"`
	Error      string          `json:"error,omitempty"`
}

// ConsequenceStats represents statistics about consequence usage
type ConsequenceStats struct {
	TotalConsequences int     `json:"totalConsequences"`
	TotalExecutions   int     `json:"totalExecutions"`
	SuccessRate       float64 `json:"successRate"`

	ByCategory map[string]int `json:"byCategory"`
	ByType     map[string]int `json:"byType"`
	BySeverity map[string]int `json:"bySeverity"`
	ByStyle    map[string]int `json:"byStyle"`

	MostUsed       []string `json:"mostUsed"`
	LeastUsed      []string `json:"leastUsed"`
	MostSuccessful []string `json:"mostSuccessful"`

	LastExecution  time.Time `json:"lastExecution"`
	FirstExecution time.Time `json:"firstExecution"`
}

// ConsequenceHistory represents the history of consequence executions
type ConsequenceHistory struct {
	ExecutionID   string                 `json:"executionId"`
	ConsequenceID string                 `json:"consequenceId"`
	Timestamp     time.Time              `json:"timestamp"`
	Success       bool                   `json:"success"`
	DurationMs    int64                  `json:"durationMs"`
	Trigger       string                 `json:"trigger"`
	SessionID     string                 `json:"sessionId"`
	GameID        string                 `json:"gameId"`
	Context       map[string]interface{} `json:"context,omitempty"`
}

// =============================================================================
// Preset Consequences
// =============================================================================

// DefaultConsequences returns a list of default consequences
func DefaultConsequences() []Consequence {
	return []Consequence{
		// Reward consequences
		{
			ID:          "reward_tens_gentle",
			Name:        "Gentle TENS Reward",
			Description: "A gentle TENS stimulation as a reward",
			Category:    CategoryReward,
			Type:        TypeTensShock,
			Style:       StyleLeniant,
			Severity:    SeverityVeryLow,
			Intensity:   10.0,
			DurationMs:  1000,
			CooldownMs:  5000,
			Actions: []ConsequenceAction{
				{
					ID:               "tens_pulse_1",
					Name:             "TENS Pulse",
					Description:      "Single TENS pulse",
					Type:             TypeTensShock,
					Category:         CategoryReward,
					Intensity:        10.0,
					DurationMs:       100,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.8,
			Enabled:     true,
			Tags:        []string{"reward", "tens", "gentle"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "reward_pleasure_burst",
			Name:        "Pleasure Burst",
			Description: "A burst of pleasurable stimulation",
			Category:    CategoryReward,
			Type:        TypePleasureBurst,
			Style:       StyleLeniant,
			Severity:    SeverityLow,
			Intensity:   20.0,
			DurationMs:  2000,
			CooldownMs:  10000,
			Actions: []ConsequenceAction{
				{
					ID:               "pleasure_pulse",
					Name:             "Pleasure Pulse",
					Description:      "Pleasurable stimulation pulse",
					Type:             TypePleasureBurst,
					Category:         CategoryReward,
					Intensity:        20.0,
					DurationMs:       2000,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.7,
			Enabled:     true,
			Tags:        []string{"reward", "pleasure", "burst"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "reward_intensity_decrease",
			Name:        "Intensity Decrease",
			Description: "Decrease vacuum intensity as a reward",
			Category:    CategoryReward,
			Type:        TypeIntensityDecrease,
			Style:       StyleLeniant,
			Severity:    SeverityLow,
			Intensity:   20.0, // Percentage decrease
			DurationMs:  5000,
			CooldownMs:  15000,
			Actions: []ConsequenceAction{
				{
					ID:               "intensity_down",
					Name:             "Intensity Down",
					Description:      "Decrease vacuum intensity",
					Type:             TypeIntensityDecrease,
					Category:         CategoryReward,
					Intensity:        20.0,
					DurationMs:       5000,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.9,
			Enabled:     true,
			Tags:        []string{"reward", "intensity", "decrease"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "reward_audio_praise",
			Name:        "Audio Praise",
			Description: "Play a praising audio message",
			Category:    CategoryReward,
			Type:        TypeAudioReward,
			Style:       StylePsychological,
			Severity:    SeverityVeryLow,
			Intensity:   1.0,
			DurationMs:  3000,
			CooldownMs:  5000,
			Actions: []ConsequenceAction{
				{
					ID:               "audio_praise",
					Name:             "Praise Audio",
					Description:      "Play praise message",
					Type:             TypeAudioReward,
					Category:         CategoryReward,
					Intensity:        1.0,
					DurationMs:       3000,
					RequiresHardware: false,
					Enabled:          true,
				},
			},
			Probability: 1.0,
			Enabled:     true,
			Tags:        []string{"reward", "audio", "praise"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},

		// Punishment consequences
		{
			ID:          "punishment_tens_mild",
			Name:        "Mild TENS Punishment",
			Description: "A mild TENS shock as punishment",
			Category:    CategoryPunishment,
			Type:        TypeTensShock,
			Style:       StyleStrict,
			Severity:    SeverityMedium,
			Intensity:   30.0,
			DurationMs:  500,
			CooldownMs:  30000,
			Actions: []ConsequenceAction{
				{
					ID:               "tens_shock_1",
					Name:             "TENS Shock",
					Description:      "Mild electric shock",
					Type:             TypeTensShock,
					Category:         CategoryPunishment,
					Intensity:        30.0,
					DurationMs:       500,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.8,
			Enabled:     true,
			Tags:        []string{"punishment", "tens", "shock", "mild"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:            "punishment_tens_strong",
			Name:          "Strong TENS Punishment",
			Description:   "A strong TENS shock as punishment",
			Category:      CategoryPunishment,
			Type:          TypeTensShock,
			Style:         StyleStrict,
			Severity:      SeverityHigh,
			Intensity:     60.0,
			DurationMs:    1000,
			CooldownMs:    60000,
			MinCooldownMs: 30000,
			MaxCooldownMs: 120000,
			Actions: []ConsequenceAction{
				{
					ID:               "tens_shock_2",
					Name:             "Strong TENS Shock",
					Description:      "Strong electric shock",
					Type:             TypeTensShock,
					Category:         CategoryPunishment,
					Intensity:        60.0,
					DurationMs:       1000,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.6,
			Enabled:     true,
			Tags:        []string{"punishment", "tens", "shock", "strong"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "punishment_intensity_increase",
			Name:        "Intensity Increase",
			Description: "Increase vacuum intensity as punishment",
			Category:    CategoryPunishment,
			Type:        TypeIntensityIncrease,
			Style:       StyleStrict,
			Severity:    SeverityMedium,
			Intensity:   30.0, // Percentage increase
			DurationMs:  10000,
			CooldownMs:  30000,
			Actions: []ConsequenceAction{
				{
					ID:               "intensity_up",
					Name:             "Intensity Up",
					Description:      "Increase vacuum intensity",
					Type:             TypeIntensityIncrease,
					Category:         CategoryPunishment,
					Intensity:        30.0,
					DurationMs:       10000,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.9,
			Enabled:     true,
			Tags:        []string{"punishment", "intensity", "increase"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "punishment_denial_extension",
			Name:        "Denial Extension",
			Description: "Extend denial period as punishment",
			Category:    CategoryPunishment,
			Type:        TypeDenialExtension,
			Style:       StylePsychological,
			Severity:    SeverityHigh,
			Intensity:   1.0,    // Multiplier
			DurationMs:  300000, // 5 minutes
			CooldownMs:  60000,
			Actions: []ConsequenceAction{
				{
					ID:               "denial_extend",
					Name:             "Extend Denial",
					Description:      "Extend denial period",
					Type:             TypeDenialExtension,
					Category:         CategoryPunishment,
					Intensity:        1.0,
					DurationMs:       300000,
					RequiresHardware: false,
					Enabled:          true,
				},
			},
			Probability: 0.7,
			Enabled:     true,
			Tags:        []string{"punishment", "denial", "extension"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "punishment_audio_warning",
			Name:        "Audio Warning",
			Description: "Play a warning audio message",
			Category:    CategoryWarning,
			Type:        TypeAudioWarning,
			Style:       StylePsychological,
			Severity:    SeverityLow,
			Intensity:   1.0,
			DurationMs:  2000,
			CooldownMs:  10000,
			Actions: []ConsequenceAction{
				{
					ID:               "audio_warning",
					Name:             "Warning Audio",
					Description:      "Play warning message",
					Type:             TypeAudioWarning,
					Category:         CategoryWarning,
					Intensity:        1.0,
					DurationMs:       2000,
					RequiresHardware: false,
					Enabled:          true,
				},
			},
			Probability: 1.0,
			Enabled:     true,
			Tags:        []string{"warning", "audio"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "punishment_haptic_pulse",
			Name:        "Haptic Pulse",
			Description: "A haptic pulse as a warning",
			Category:    CategoryWarning,
			Type:        TypeHapticPulse,
			Style:       StyleLeniant,
			Severity:    SeverityLow,
			Intensity:   20.0,
			DurationMs:  200,
			CooldownMs:  5000,
			Actions: []ConsequenceAction{
				{
					ID:               "haptic_pulse",
					Name:             "Haptic Pulse",
					Description:      "Single haptic pulse",
					Type:             TypeHapticPulse,
					Category:         CategoryWarning,
					Intensity:        20.0,
					DurationMs:       200,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.8,
			Enabled:     true,
			Tags:        []string{"warning", "haptic", "pulse"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},

		// System consequences
		{
			ID:          "system_pattern_switch",
			Name:        "Pattern Switch",
			Description: "Switch to a different vacuum pattern",
			Category:    CategorySystem,
			Type:        TypePatternSwitch,
			Style:       StyleRandom,
			Severity:    SeverityMedium,
			Intensity:   1.0,
			DurationMs:  0,
			CooldownMs:  15000,
			Actions: []ConsequenceAction{
				{
					ID:               "pattern_switch",
					Name:             "Switch Pattern",
					Description:      "Change vacuum pattern",
					Type:             TypePatternSwitch,
					Category:         CategorySystem,
					Intensity:        1.0,
					DurationMs:       0,
					RequiresHardware: true,
					Enabled:          true,
				},
			},
			Probability: 0.5,
			Enabled:     true,
			Tags:        []string{"system", "pattern", "switch"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
		{
			ID:          "system_score_penalty",
			Name:        "Score Penalty",
			Description: "Deduct points from the score",
			Category:    CategorySystem,
			Type:        TypeScorePenalty,
			Style:       StyleStrict,
			Severity:    SeverityMedium,
			Intensity:   100.0, // Points to deduct
			DurationMs:  0,
			CooldownMs:  5000,
			Actions: []ConsequenceAction{
				{
					ID:               "score_penalty",
					Name:             "Deduct Score",
					Description:      "Deduct points",
					Type:             TypeScorePenalty,
					Category:         CategorySystem,
					Intensity:        100.0,
					DurationMs:       0,
					RequiresHardware: false,
					Enabled:          true,
				},
			},
			Probability: 1.0,
			Enabled:     true,
			Tags:        []string{"system", "score", "penalty"},
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		},
	}
}

// =============================================================================
// Consequence Director Agent
// =============================================================================

// ConsequenceDirector manages and executes consequences
type ConsequenceDirector struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config ConsequenceConfig

	// State
	isActive bool

	// Consequence library
	consequences map[string]Consequence
	categories   map[string][]string

	// Execution state
	activeConsequences map[string]*ConsequenceExecution
	executionHistory   []ConsequenceHistory

	// Statistics
	stats ConsequenceStats

	// Callbacks (to be set by integration)
	executeHardwareAction func(consequence Consequence, action ConsequenceAction) bool
	logMessageFunc        func(message string)

	// Counters
	executionCounter int
}

// ConsequenceConfig holds configuration for the ConsequenceDirector
type ConsequenceConfig struct {
	// Behavior settings
	DefaultStyle    ConsequenceStyle    `json:"defaultStyle"`
	DefaultSeverity ConsequenceSeverity `json:"defaultSeverity"`
	DefaultCategory ConsequenceCategory `json:"defaultCategory"`

	// Timing
	MinCooldownMs     int64 `json:"minCooldownMs"`
	MaxCooldownMs     int64 `json:"maxCooldownMs"`
	DefaultCooldownMs int64 `json:"defaultCooldownMs"`

	// Probability
	BaseProbability  float64 `json:"baseProbability"`
	EnableRandomness bool    `json:"enableRandomness"`
	RandomnessFactor float64 `json:"randomnessFactor"`

	// Escalation
	EnableEscalation bool    `json:"enableEscalation"`
	EscalationSteps  int     `json:"escalationSteps"`
	EscalationFactor float64 `json:"escalationFactor"`

	// Behavior
	PreferRewards     bool `json:"preferRewards"`
	PreferPunishments bool `json:"preferPunishments"`
	TrackHistory      bool `json:"trackHistory"`

	// Limits
	MaxHistorySize        int `json:"maxHistorySize"`
	MaxActiveConsequences int `json:"maxActiveConsequences"`
}

// DefaultConsequenceConfig returns the default configuration
func DefaultConsequenceConfig() ConsequenceConfig {
	return ConsequenceConfig{
		DefaultStyle:    StyleStrict,
		DefaultSeverity: SeverityMedium,
		DefaultCategory: CategoryPunishment,

		MinCooldownMs:     5000,
		MaxCooldownMs:     120000,
		DefaultCooldownMs: 30000,

		BaseProbability:  1.0,
		EnableRandomness: true,
		RandomnessFactor: 0.1,

		EnableEscalation: false,
		EscalationSteps:  5,
		EscalationFactor: 1.2,

		PreferRewards:     false,
		PreferPunishments: false,
		TrackHistory:      true,

		MaxHistorySize:        1000,
		MaxActiveConsequences: 10,
	}
}

// ConsequenceExecution represents an active consequence execution
type ConsequenceExecution struct {
	ID               string                 `json:"id"`
	Consequence      Consequence            `json:"consequence"`
	StartTime        time.Time              `json:"startTime"`
	EndTime          time.Time              `json:"endTime"`
	State            ConsequenceState       `json:"state"`
	CurrentAction    int                    `json:"currentAction"`
	CompletedActions []int                  `json:"completedActions"`
	FailedActions    []int                  `json:"failedActions"`
	Context          map[string]interface{} `json:"context,omitempty"`
	Result           *ConsequenceResult     `json:"result,omitempty"`
}

// ConsequenceState represents the execution state of a consequence
type ConsequenceState string

const (
	ConsequenceStatePending   ConsequenceState = "pending"
	ConsequenceStateStarting  ConsequenceState = "starting"
	ConsequenceStateExecuting ConsequenceState = "executing"
	ConsequenceStatePaused    ConsequenceState = "paused"
	ConsequenceStateCompleted ConsequenceState = "completed"
	ConsequenceStateFailed    ConsequenceState = "failed"
	ConsequenceStateCancelled ConsequenceState = "cancelled"
)

// NewConsequenceDirector creates a new ConsequenceDirector
func NewConsequenceDirector() *ConsequenceDirector {
	director := &ConsequenceDirector{
		BaseAgent: core.NewBaseAgent(
			"consequence_director",
			"Consequence Director",
			"Manages and executes consequences for game events",
		),
		config:             DefaultConsequenceConfig(),
		isActive:           false,
		consequences:       make(map[string]Consequence),
		categories:         make(map[string][]string),
		activeConsequences: make(map[string]*ConsequenceExecution),
		executionHistory:   make([]ConsequenceHistory, 0),
		stats: ConsequenceStats{
			ByCategory: make(map[string]int),
			ByType:     make(map[string]int),
			BySeverity: make(map[string]int),
			ByStyle:    make(map[string]int),
		},
	}

	// Set agent properties
	config := director.GetConfig()
	config.Priority = core.AgentPriorityHigh
	config.Enabled = true
	config.AutoStart = true
	director.SetConfig(config)

	// Load default consequences
	director.loadDefaultConsequences()

	// Set up message handlers
	director.setupMessageHandlers()

	return director
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (d *ConsequenceDirector) Initialize(config core.AgentConfig) error {
	if err := d.BaseAgent.Initialize(config); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.isActive = false
	d.activeConsequences = make(map[string]*ConsequenceExecution)
	d.executionHistory = make([]ConsequenceHistory, 0)

	d.LogInfo("ConsequenceDirector initialized")
	return nil
}

// Start starts the agent
func (d *ConsequenceDirector) Start() error {
	if err := d.BaseAgent.Start(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.isActive = true
	d.LogInfo("ConsequenceDirector started - consequence management active")
	return nil
}

// Stop stops the agent
func (d *ConsequenceDirector) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.isActive = false

	// Cancel all active consequences
	for id, execution := range d.activeConsequences {
		execution.State = ConsequenceStateCancelled
		d.logExecution(*execution)
		delete(d.activeConsequences, id)
	}

	return d.BaseAgent.Stop()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (d *ConsequenceDirector) SetConfig(config core.AgentConfig) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.BaseAgent.SetConfig(config)
}

// SetConsequenceConfig sets the consequence-specific configuration
func (d *ConsequenceDirector) SetConsequenceConfig(config ConsequenceConfig) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.config = config
	d.LogInfo("Consequence configuration updated")
}

// =============================================================================
// Hardware Integration
// =============================================================================

// SetHardwareCallback sets the hardware action callback
func (d *ConsequenceDirector) SetHardwareCallback(
	callback func(consequence Consequence, action ConsequenceAction) bool,
) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.executeHardwareAction = callback
	d.LogInfo("Hardware callback set")
}

// =============================================================================
// Consequence Library
// =============================================================================

// loadDefaultConsequences loads the default consequences
func (d *ConsequenceDirector) loadDefaultConsequences() {
	defaultConsequences := DefaultConsequences()

	for i := range defaultConsequences {
		consequence := &defaultConsequences[i]
		d.addConsequence(*consequence)
	}

	d.LogInfo(fmt.Sprintf("Loaded %d default consequences", len(defaultConsequences)))
}

// addConsequence adds a consequence to the library
func (d *ConsequenceDirector) addConsequence(consequence Consequence) {
	d.consequences[consequence.ID] = consequence

	// Add to categories
	category := string(consequence.Category)
	if _, ok := d.categories[category]; !ok {
		d.categories[category] = make([]string, 0)
	}
	d.categories[category] = append(d.categories[category], consequence.ID)

	// Reset cooldown
	consequence.LastUsed = time.Time{}
	consequence.NextAvailable = time.Time{}
	consequence.UsageCount = 0

	d.consequences[consequence.ID] = consequence
}

// AddConsequence adds a consequence to the library (public method)
func (d *ConsequenceDirector) AddConsequence(consequence Consequence) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.addConsequence(consequence)
	d.LogInfo(fmt.Sprintf("Consequence added: %s", consequence.ID))
}

// RemoveConsequence removes a consequence from the library
func (d *ConsequenceDirector) RemoveConsequence(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if consequence, ok := d.consequences[id]; ok {
		// Remove from category
		category := string(consequence.Category)
		if categoryIds, ok := d.categories[category]; ok {
			for i, cid := range categoryIds {
				if cid == id {
					d.categories[category] = append(categoryIds[:i], categoryIds[i+1:]...)
					break
				}
			}
		}

		delete(d.consequences, id)
		d.LogInfo(fmt.Sprintf("Consequence removed: %s", id))
	}
}

// GetConsequence returns a consequence by ID
func (d *ConsequenceDirector) GetConsequence(id string) (Consequence, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	consequence, ok := d.consequences[id]
	return consequence, ok
}

// ListConsequences returns all consequences, optionally filtered by category
func (d *ConsequenceDirector) ListConsequences(category string) []Consequence {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if category != "" {
		if categoryIds, ok := d.categories[category]; ok {
			consequences := make([]Consequence, 0)
			for _, id := range categoryIds {
				if c, ok := d.consequences[id]; ok {
					consequences = append(consequences, c)
				}
			}
			return consequences
		}
		return nil
	}

	consequences := make([]Consequence, 0)
	for _, c := range d.consequences {
		consequences = append(consequences, c)
	}
	return consequences
}

// GetConsequencesByType returns consequences of a specific type
func (d *ConsequenceDirector) GetConsequencesByType(consequenceType ConsequenceType) []Consequence {
	d.mu.RLock()
	defer d.mu.RUnlock()

	consequences := make([]Consequence, 0)
	for _, c := range d.consequences {
		if c.Type == consequenceType {
			consequences = append(consequences, c)
		}
	}
	return consequences
}

// =============================================================================
// Consequence Execution
// =============================================================================

// TriggerConsequence triggers a consequence by ID
func (d *ConsequenceDirector) TriggerConsequence(id string, reason string, context map[string]interface{}) (*ConsequenceResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.triggerConsequenceLocked(id, reason, context)
}

// triggerConsequenceLocked is TriggerConsequence with the lock already held.
//
// TriggerByCategory holds d.mu while it picks a consequence and then called
// the public method, which locks d.mu again. sync.Mutex is not reentrant, so
// the consequence director wedged the first time anything triggered a
// consequence by category - and its edge_detected handler does exactly that,
// so one edge during a session was enough. Because delivery is synchronous,
// the wedged director then blocked whoever broadcast the edge.
func (d *ConsequenceDirector) triggerConsequenceLocked(id string, reason string, context map[string]interface{}) (*ConsequenceResult, error) {
	consequence, ok := d.consequences[id]
	if !ok {
		return nil, fmt.Errorf("consequence not found: %s", id)
	}

	if !consequence.Enabled {
		return nil, fmt.Errorf("consequence disabled: %s", id)
	}

	// Check cooldown
	if !consequence.NextAvailable.IsZero() && time.Now().Before(consequence.NextAvailable) {
		return nil, fmt.Errorf("consequence on cooldown: %s", id)
	}

	// Check max uses
	if consequence.MaxUses > 0 && consequence.UsageCount >= consequence.MaxUses {
		return nil, fmt.Errorf("consequence max uses reached: %s", id)
	}

	// Create execution
	execution := &ConsequenceExecution{
		ID:          d.generateExecutionID(),
		Consequence: consequence,
		StartTime:   time.Now(),
		State:       ConsequenceStatePending,
		Context:     context,
	}

	// Store execution
	d.activeConsequences[execution.ID] = execution

	// Execute asynchronously
	go d.executeConsequence(execution, reason)

	return nil, nil
}

// TriggerByCategory triggers a random consequence from a category
func (d *ConsequenceDirector) TriggerByCategory(
	category ConsequenceCategory,
	style ConsequenceStyle,
	severity ConsequenceSeverity,
	reason string,
	context map[string]interface{},
) (*ConsequenceResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Get consequences for category
	categoryStr := string(category)
	categoryIds, ok := d.categories[categoryStr]
	if !ok || len(categoryIds) == 0 {
		return nil, fmt.Errorf("no consequences found for category: %s", category)
	}

	// Filter by style and severity if specified
	filtered := make([]string, 0)
	for _, id := range categoryIds {
		if c, ok := d.consequences[id]; ok && c.Enabled {
			// Check cooldown
			if !c.NextAvailable.IsZero() && time.Now().Before(c.NextAvailable) {
				continue
			}

			// Check max uses
			if c.MaxUses > 0 && c.UsageCount >= c.MaxUses {
				continue
			}

			// Check style
			if style != "" && c.Style != style {
				// If we're preferring a style but it's not available, include others
				if d.config.EnableRandomness {
					filtered = append(filtered, id)
				} else {
					continue
				}
			}

			// Check severity
			if severity != "" && c.Severity != severity {
				// Include if randomness is enabled
				if d.config.EnableRandomness {
					filtered = append(filtered, id)
				} else {
					continue
				}
			}

			// Always include if no filtering
			filtered = append(filtered, id)
		}
	}

	if len(filtered) == 0 {
		return nil, fmt.Errorf("no available consequences for category: %s with style: %s, severity: %s",
			category, style, severity)
	}

	// Select random consequence
	index := rand.Intn(len(filtered))
	consequenceID := filtered[index]

	// Trigger the selected consequence. Locked variant: d.mu is already held.
	return d.triggerConsequenceLocked(consequenceID, reason, context)
}

// TriggerByID triggers a consequence by ID (public method)
func (d *ConsequenceDirector) TriggerByID(
	id string,
	reason string,
	context map[string]interface{},
) (*ConsequenceResult, error) {
	return d.TriggerConsequence(id, reason, context)
}

// TriggerRandom triggers a random consequence
func (d *ConsequenceDirector) TriggerRandom(
	reason string,
	context map[string]interface{},
) (*ConsequenceResult, error) {
	// The write lock, not the read lock: this ends by triggering, which
	// mutates. It previously took RLock and then called the public
	// TriggerConsequence, which wants the write lock - a read lock held while
	// asking for the write lock on the same RWMutex is a deadlock.
	d.mu.Lock()
	defer d.mu.Unlock()

	// Get all enabled consequences
	available := make([]string, 0)
	for id, c := range d.consequences {
		if c.Enabled {
			// Check cooldown
			if !c.NextAvailable.IsZero() && time.Now().Before(c.NextAvailable) {
				continue
			}

			// Check max uses
			if c.MaxUses > 0 && c.UsageCount >= c.MaxUses {
				continue
			}

			available = append(available, id)
		}
	}

	if len(available) == 0 {
		return nil, fmt.Errorf("no available consequences")
	}

	// Select random. Locked variant: d.mu is already held.
	index := rand.Intn(len(available))
	return d.triggerConsequenceLocked(available[index], reason, context)
}

// executeConsequence executes a consequence
func (d *ConsequenceDirector) executeConsequence(execution *ConsequenceExecution, reason string) {
	d.mu.Lock()
	consequence := execution.Consequence

	// Check if we should proceed
	if execution.State == ConsequenceStateCancelled {
		d.mu.Unlock()
		return
	}

	execution.State = ConsequenceStateStarting
	d.mu.Unlock()

	// Emit starting event
	d.emitConsequenceStarting(consequence, reason)

	// Wait for delay if configured
	if consequence.DelayMs > 0 {
		time.Sleep(time.Duration(consequence.DelayMs) * time.Millisecond)
	}

	d.mu.Lock()

	// Check again
	if execution.State == ConsequenceStateCancelled {
		d.mu.Unlock()
		return
	}

	execution.State = ConsequenceStateExecuting
	result := &ConsequenceResult{
		ConsequenceID: consequence.ID,
		StartTime:     time.Now(),
		Actions:       make([]ConsequenceActionResult, 0),
		Success:       true,
	}

	// Execute each action
	for i, action := range consequence.Actions {
		d.mu.Unlock()

		// Execute action
		actionResult := d.executeAction(consequence, action, execution.Context)

		d.mu.Lock()

		// Check if cancelled
		if execution.State == ConsequenceStateCancelled {
			result.Success = false
			result.Message = "Consequence cancelled"
			break
		}

		result.Actions = append(result.Actions, actionResult)

		if !actionResult.Success {
			result.Success = false
			execution.FailedActions = append(execution.FailedActions, i)

			// Check if we should continue
			if !consequence.AllowRepeat && action.RepeatCount > 0 {
				// Continue with next action
				continue
			}

			// For critical actions, stop execution
			if action.Category == CategoryPunishment && consequence.Severity == SeverityCritical {
				break
			}
		}

		execution.CompletedActions = append(execution.CompletedActions, i)
		execution.CurrentAction = i + 1

		// Add delay between actions if configured
		if i < len(consequence.Actions)-1 && consequence.DelayMs > 0 {
			d.mu.Unlock()
			time.Sleep(time.Duration(consequence.DelayMs) * time.Millisecond)
			d.mu.Lock()
		}
	}

	// Mark as complete
	execution.EndTime = time.Now()
	execution.State = ConsequenceStateCompleted
	execution.Result = result

	// Update consequence
	consequence.LastUsed = time.Now()
	consequence.UsageCount++

	// Set next available time
	cooldown := consequence.CooldownMs
	if cooldown == 0 {
		cooldown = d.config.DefaultCooldownMs
	}

	// Apply randomness to cooldown
	if d.config.EnableRandomness {
		cooldown = int64(float64(cooldown) * (1.0 + (rand.Float64()-0.5)*d.config.RandomnessFactor))
	}

	consequence.NextAvailable = time.Now().Add(time.Duration(cooldown) * time.Millisecond)
	d.consequences[consequence.ID] = consequence

	// Log execution
	d.logExecution(*execution)

	// Update statistics
	d.updateStatistics(*execution)

	// Remove from active
	delete(d.activeConsequences, execution.ID)

	d.mu.Unlock()

	// Emit completion event
	if result.Success {
		d.emitConsequenceCompleted(consequence, result, reason)
	} else {
		d.emitConsequenceFailed(consequence, result, reason)
	}
}

// executeAction executes a single action
func (d *ConsequenceDirector) executeAction(
	consequence Consequence,
	action ConsequenceAction,
	context map[string]interface{},
) ConsequenceActionResult {
	result := ConsequenceActionResult{
		ActionID:   action.ID,
		ActionType: action.Type,
		Success:    true,
		StartTime:  time.Now(),
	}

	// Check if hardware is required but not available
	if action.RequiresHardware && d.executeHardwareAction == nil {
		result.Success = false
		result.Message = "Hardware not available"
		result.Error = "no hardware callback"
		result.EndTime = time.Now()
		result.DurationMs = result.EndTime.Sub(result.StartTime).Milliseconds()

		return result
	}

	// Execute based on action type
	switch action.Type {
	case TypeTensShock:
		// Execute TENS shock
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "TENS execution failed"
			}
		}

	case TypeIntensityIncrease:
		// Increase vacuum intensity
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Intensity increase failed"
			}
		}

	case TypeIntensityDecrease:
		// Decrease vacuum intensity
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Intensity decrease failed"
			}
		}

	case TypeDenialExtension:
		// Extend denial period
		// This would be handled by the game director
		result.Message = fmt.Sprintf("Denial extended by %dms", action.DurationMs)

	case TypeDenialReduction:
		// Reduce denial period
		result.Message = fmt.Sprintf("Denial reduced by %dms", action.DurationMs)

	case TypePleasureBurst:
		// Execute pleasure burst
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Pleasure burst failed"
			}
		}

	case TypeAudioWarning:
		// Play audio warning
		// This would be handled by the dialogue agent
		result.Message = "Audio warning played"

	case TypeAudioReward:
		// Play audio reward
		result.Message = "Audio reward played"

	case TypeVisualWarning:
		// Show visual warning
		result.Message = "Visual warning shown"

	case TypeVisualReward:
		// Show visual reward
		result.Message = "Visual reward shown"

	case TypeHapticPulse:
		// Execute haptic pulse
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Haptic pulse failed"
			}
		}

	case TypeHapticPattern:
		// Execute haptic pattern
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Haptic pattern failed"
			}
		}

	case TypeTimeBonus:
		// Add time bonus
		result.Message = fmt.Sprintf("Time bonus: %dms", action.DurationMs)

	case TypeTimePenalty:
		// Subtract time
		result.Message = fmt.Sprintf("Time penalty: %dms", action.DurationMs)

	case TypePatternSwitch:
		// Switch pattern
		if d.executeHardwareAction != nil {
			success := d.executeHardwareAction(consequence, action)
			if !success {
				result.Success = false
				result.Error = "Pattern switch failed"
			}
		}

	case TypePatternUnlock:
		// Unlock pattern
		result.Message = "Pattern unlocked"

	case TypeGameUnlock:
		// Unlock game
		result.Message = "Game unlocked"

	case TypeScoreBonus:
		// Add score
		result.Message = fmt.Sprintf("Score bonus: %.0f", action.Intensity)

	case TypeScorePenalty:
		// Subtract score
		result.Message = fmt.Sprintf("Score penalty: %.0f", action.Intensity)

	case TypeEdgeReward:
		// Reward for edging
		result.Message = "Edge reward"

	case TypeEdgePenalty:
		// Penalty for edging
		result.Message = "Edge penalty"

	case TypeCustomAction:
		// Custom action
		result.Message = "Custom action executed"

	default:
		result.Success = false
		result.Message = "Unknown action type"
		result.Error = fmt.Sprintf("unknown action type: %s", action.Type)
	}

	// Handle repeats
	if action.RepeatCount > 0 && result.Success {
		// Repeat the action
		for i := 0; i < action.RepeatCount; i++ {
			if action.RepeatDelay > 0 {
				time.Sleep(time.Duration(action.RepeatDelay) * time.Millisecond)
			}

			// Execute again
			actionResult := d.executeAction(consequence, action, context)
			if !actionResult.Success {
				result.Success = false
				break
			}
		}
	}

	result.EndTime = time.Now()
	result.DurationMs = result.EndTime.Sub(result.StartTime).Milliseconds()

	return result
}

// =============================================================================
// State Accessors
// =============================================================================

// GetActiveConsequences returns all active consequences
func (d *ConsequenceDirector) GetActiveConsequences() map[string]*ConsequenceExecution {
	d.mu.RLock()
	defer d.mu.RUnlock()

	executions := make(map[string]*ConsequenceExecution)
	for id, execution := range d.activeConsequences {
		executions[id] = execution
	}
	return executions
}

// GetExecution returns an execution by ID
func (d *ConsequenceDirector) GetExecution(id string) (*ConsequenceExecution, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	execution, ok := d.activeConsequences[id]
	return execution, ok
}

// GetHistory returns the execution history
func (d *ConsequenceDirector) GetHistory(limit int) []ConsequenceHistory {
	d.mu.RLock()
	defer d.mu.RUnlock()

	history := make([]ConsequenceHistory, 0)
	start := 0
	if limit > 0 && len(d.executionHistory) > limit {
		start = len(d.executionHistory) - limit
	}

	for i := start; i < len(d.executionHistory); i++ {
		history = append(history, d.executionHistory[i])
	}

	return history
}

// GetStatistics returns consequence statistics
func (d *ConsequenceDirector) GetStatistics() ConsequenceStats {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return d.stats
}

// CancelConsequence cancels an active consequence
func (d *ConsequenceDirector) CancelConsequence(executionID string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cancelConsequenceLocked(executionID)
}

// cancelConsequenceLocked is CancelConsequence with the lock already held.
// CancelAllConsequences holds d.mu while it walks the active map and called
// the public method, which locks d.mu again; sync.Mutex is not reentrant, so
// cancelling everything hung as soon as there was anything to cancel - which
// is exactly when a session is being torn down.
func (d *ConsequenceDirector) cancelConsequenceLocked(executionID string) bool {
	execution, ok := d.activeConsequences[executionID]
	if !ok {
		return false
	}

	execution.State = ConsequenceStateCancelled
	execution.EndTime = time.Now()

	// Log execution
	d.logExecution(*execution)

	// Remove from active
	delete(d.activeConsequences, executionID)

	// Update statistics
	d.stats.TotalExecutions++

	return true
}

// CancelAllConsequences cancels all active consequences
func (d *ConsequenceDirector) CancelAllConsequences() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	count := 0
	// Collect first: cancelConsequenceLocked deletes from this map.
	ids := make([]string, 0, len(d.activeConsequences))
	for id := range d.activeConsequences {
		ids = append(ids, id)
	}
	for _, id := range ids {
		if d.cancelConsequenceLocked(id) {
			count++
		}
	}

	return count
}

// =============================================================================
// Logging and Statistics
// =============================================================================

// logExecution logs an execution
func (d *ConsequenceDirector) logExecution(execution ConsequenceExecution) {
	// Add to history
	history := ConsequenceHistory{
		ExecutionID:   execution.ID,
		ConsequenceID: execution.Consequence.ID,
		Timestamp:     execution.StartTime,
		Success:       execution.State == ConsequenceStateCompleted,
		DurationMs:    execution.EndTime.Sub(execution.StartTime).Milliseconds(),
		Trigger:       execution.Consequence.Trigger,
		SessionID:     execution.Consequence.SessionID,
		GameID:        execution.Consequence.GameID,
		Context:       execution.Context,
	}

	d.executionHistory = append(d.executionHistory, history)

	// Keep history size reasonable
	if len(d.executionHistory) > d.config.MaxHistorySize {
		d.executionHistory = d.executionHistory[len(d.executionHistory)-d.config.MaxHistorySize:]
	}
}

// updateStatistics updates the statistics
func (d *ConsequenceDirector) updateStatistics(execution ConsequenceExecution) {
	consequence := execution.Consequence

	d.stats.TotalExecutions++

	// Update by category
	d.stats.ByCategory[string(consequence.Category)]++

	// Update by type
	d.stats.ByType[string(consequence.Type)]++

	// Update by severity
	d.stats.BySeverity[string(consequence.Severity)]++

	// Update by style
	d.stats.ByStyle[string(consequence.Style)]++

	// Update success rate
	if execution.State == ConsequenceStateCompleted {
		d.stats.SuccessRate = (d.stats.SuccessRate*float64(d.stats.TotalExecutions-1) + 1.0) / float64(d.stats.TotalExecutions)
	} else {
		d.stats.SuccessRate = (d.stats.SuccessRate*float64(d.stats.TotalExecutions-1) + 0.0) / float64(d.stats.TotalExecutions)
	}

	// Update timestamps
	if d.stats.FirstExecution.IsZero() {
		d.stats.FirstExecution = execution.StartTime
	}
	d.stats.LastExecution = execution.EndTime
}

// =============================================================================
// Event Emission
// =============================================================================

func (d *ConsequenceDirector) emitConsequenceStarting(consequence Consequence, reason string) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"consequence": consequence,
		"reason":      reason,
		"timestamp":   time.Now(),
	}

	msg := core.NewAgentMessage("consequence_starting", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *ConsequenceDirector) emitConsequenceCompleted(
	consequence Consequence,
	result *ConsequenceResult,
	reason string,
) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"consequence": consequence,
		"result":      result,
		"reason":      reason,
		"timestamp":   time.Now(),
	}

	msg := core.NewAgentMessage("consequence_completed", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *ConsequenceDirector) emitConsequenceFailed(
	consequence Consequence,
	result *ConsequenceResult,
	reason string,
) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"consequence": consequence,
		"result":      result,
		"reason":      reason,
		"timestamp":   time.Now(),
	}

	msg := core.NewAgentMessage("consequence_failed", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Message Handlers
// =============================================================================

func (d *ConsequenceDirector) setupMessageHandlers() {
	// Handle consequence trigger requests
	d.OnMessage("trigger_consequence", func(msg *core.AgentMessage) {
		var data struct {
			ID       string                 `json:"id"`
			Category string                 `json:"category"`
			Style    string                 `json:"style"`
			Severity string                 `json:"severity"`
			Reason   string                 `json:"reason"`
			Context  map[string]interface{} `json:"context,omitempty"`
		}

		if err := msg.GetPayload(&data); err != nil {
			d.LogError(fmt.Sprintf("Failed to parse trigger consequence: %v", err))
			return
		}

		var result *ConsequenceResult
		var err error

		if data.ID != "" {
			result, err = d.TriggerByID(data.ID, data.Reason, data.Context)
		} else if data.Category != "" {
			category := ConsequenceCategory(data.Category)
			style := ConsequenceStyle(data.Style)
			severity := ConsequenceSeverity(data.Severity)
			result, err = d.TriggerByCategory(category, style, severity, data.Reason, data.Context)
		} else {
			result, err = d.TriggerRandom(data.Reason, data.Context)
		}

		if err != nil {
			d.LogError(fmt.Sprintf("Failed to trigger consequence: %v", err))
			return
		}

		if result != nil {
			// Emit result
			payload := map[string]interface{}{
				"result": result,
				"reason": data.Reason,
			}

			resultMsg := core.NewAgentMessage("consequence_executed", d.GetID()).
				WithPayload(payload)

			d.GetMessageBus().Broadcast(resultMsg)
		}
	})

	// Handle edge detected
	d.OnMessage(core.MessageEdgeDetected, func(msg *core.AgentMessage) {
		var data struct {
			SessionID  string  `json:"sessionId"`
			EdgeNumber int     `json:"edgeNumber"`
			Intensity  float64 `json:"intensity"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// Trigger a reward for edging
			context := map[string]interface{}{
				"sessionId":  data.SessionID,
				"edgeNumber": data.EdgeNumber,
				"intensity":  data.Intensity,
				"trigger":    "edge_detected",
			}

			// Choose a reward consequence
			if _, ok := d.TriggerByCategory(CategoryReward, "", SeverityLow, "edge detected", context); ok != nil {
				// Log or handle result
			}
		}
	})

	// Handle motion violation
	d.OnMessage(core.MessageMotionViolation, func(msg *core.AgentMessage) {
		var data struct {
			SessionID      string `json:"sessionId"`
			Severity       string `json:"severity"`
			ViolationCount int    `json:"violationCount"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// Determine severity
			var severity ConsequenceSeverity
			switch data.Severity {
			case "critical":
				severity = SeverityCritical
			case "high":
				severity = SeverityHigh
			case "medium":
				severity = SeverityMedium
			default:
				severity = SeverityLow
			}

			// Trigger a punishment
			context := map[string]interface{}{
				"sessionId":      data.SessionID,
				"violationCount": data.ViolationCount,
				"trigger":        "motion_violation",
			}

			if _, err := d.TriggerByCategory(CategoryPunishment, d.config.DefaultStyle, severity, "motion violation", context); err != nil {
				d.LogError(fmt.Sprintf("Failed to trigger punishment: %v", err))
			}
		}
	})

	// Handle orgasm detected
	d.OnMessage(core.MessageOrgasmDetected, func(msg *core.AgentMessage) {
		var data struct {
			SessionID  string  `json:"sessionId"`
			VolumeMl   float64 `json:"volumeMl"`
			Confidence float64 `json:"confidence"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// Determine severity based on volume
			var severity ConsequenceSeverity
			if data.VolumeMl >= 5.0 {
				severity = SeverityCritical
			} else if data.VolumeMl >= 2.0 {
				severity = SeverityHigh
			} else if data.VolumeMl >= 0.5 {
				severity = SeverityMedium
			} else {
				severity = SeverityLow
			}

			// Trigger a punishment
			context := map[string]interface{}{
				"sessionId":  data.SessionID,
				"volumeMl":   data.VolumeMl,
				"confidence": data.Confidence,
				"trigger":    "orgasm_detected",
			}

			if _, err := d.TriggerByCategory(CategoryPunishment, d.config.DefaultStyle, severity, "unauthorized orgasm", context); err != nil {
				d.LogError(fmt.Sprintf("Failed to trigger orgasm punishment: %v", err))
			}
		}
	})

	// Handle fluid detected
	d.OnMessage(core.MessageFluidDetected, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string  `json:"sessionId"`
			VolumeMl  float64 `json:"volumeMl"`
			Type      string  `json:"type"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// Trigger a warning or punishment based on type
			var category ConsequenceCategory
			var reason string

			switch data.Type {
			case "semen":
				category = CategoryPunishment
				reason = "semen detected"
			case "precum":
				category = CategoryWarning
				reason = "precum detected"
			default:
				category = CategoryNeutral
				reason = "fluid detected"
			}

			context := map[string]interface{}{
				"sessionId": data.SessionID,
				"volumeMl":  data.VolumeMl,
				"type":      data.Type,
				"trigger":   "fluid_detected",
			}

			if _, err := d.TriggerByCategory(category, d.config.DefaultStyle, SeverityMedium, reason, context); err != nil {
				d.LogError(fmt.Sprintf("Failed to trigger fluid consequence: %v", err))
			}
		}
	})

	// Handle game events
	d.OnMessage(core.MessageGameStarted, func(msg *core.AgentMessage) {
		var data struct {
			GameID    string `json:"gameId"`
			SessionID string `json:"sessionId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// Reset cooldowns for new game
			d.resetCooldowns()
		}
	})

	// Handle ping
	d.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, d.GetID())
		d.SendMessage(pong)
	})
}

// resetCooldowns resets cooldowns for all consequences
func (d *ConsequenceDirector) resetCooldowns() {
	d.mu.Lock()
	defer d.mu.Unlock()

	for id, consequence := range d.consequences {
		consequence.NextAvailable = time.Time{}
		d.consequences[id] = consequence
	}

	d.LogInfo("All consequence cooldowns reset")
}

// =============================================================================
// Helper Functions
// =============================================================================

func (d *ConsequenceDirector) generateExecutionID() string {
	d.executionCounter++
	return fmt.Sprintf("exec_%s_%d", d.GetID(), d.executionCounter)
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (d *ConsequenceDirector) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageEdgeDetected,
			core.MessageMotionViolation,
			core.MessageOrgasmDetected,
			core.MessageFluidDetected,
			core.MessageGameStarted,
			core.MessagePing,
			core.MessagePong,
			"trigger_consequence",
			"consequence_starting",
			"consequence_completed",
			"consequence_failed",
			"consequence_executed",
		},
		ProvidedServices: []string{
			"consequence_management",
			"consequence_execution",
			"reward_system",
			"punishment_system",
			"escalation_management",
			"hardware_integration",
		},
		RequiredServices: []string{},
		Dependencies:     []string{"game_director"},
		IsSingleton:      true,
	}
}

// =============================================================================
// Utility Functions
// =============================================================================

func init() {
	rand.Seed(time.Now().UnixNano())
}

// Prevent unused import warnings
var _ = log.Println
var _ = json.Marshal
