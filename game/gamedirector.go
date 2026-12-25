// Package game provides game session management and orchestration
package game

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// GameState represents the current game state
type GameState string

const (
	GameStateIdle        GameState = "idle"
	GameStateStarting    GameState = "starting"
	GameStateRunning     GameState = "running"
	GameStatePaused      GameState = "paused"
	GameStateEnding      GameState = "ending"
	GameStateGameOver    GameState = "game_over"
	GameStateVictory     GameState = "victory"
	GameStateDefeat      GameState = "defeat"
	GameStateWaiting     GameState = "waiting"
	GameStateCooldown    GameState = "cooldown"
	GameStateCalibrating GameState = "calibrating"
)

// GamePhase represents a phase within a game
type GamePhase string

const (
	PhasePreparation GamePhase = "preparation"
	PhaseWarmup      GamePhase = "warmup"
	PhaseMainGame    GamePhase = "main_game"
	PhaseClimax      GamePhase = "climax"
	PhaseCooldown    GamePhase = "cooldown"
	PhasePostGame    GamePhase = "post_game"
	PhaseTransition  GamePhase = "transition"
)

// GameDifficulty represents the difficulty level
type GameDifficulty string

const (
	DifficultyBeginner GameDifficulty = "beginner"
	DifficultyEasy     GameDifficulty = "easy"
	DifficultyNormal   GameDifficulty = "normal"
	DifficultyHard     GameDifficulty = "hard"
	DifficultyExpert   GameDifficulty = "expert"
	DifficultyCustom   GameDifficulty = "custom"
)

// GameMode represents the game mode
type GameMode string

const (
	ModeSinglePlayer GameMode = "single_player"
	ModeCooperative  GameMode = "cooperative"
	ModeCompetitive  GameMode = "competitive"
	ModeChallenge    GameMode = "challenge"
	ModeTraining     GameMode = "training"
	ModeEndurance    GameMode = "endurance"
	ModeSpeedrun     GameMode = "speedrun"
	ModeCustom       GameMode = "custom"
)

// GameType represents the type of game
type GameType string

const (
	// TypeFreePlay is open play: no rules, no targets, nothing to win or
	// lose, and release allowed. It existed as core.GameTypeFreePlay with
	// nothing building it, so the UI's "Free Play" button ran the "easy"
	// preset instead — TypeEdgeTraining with AllowOrgasms false. The agent
	// side's free play was therefore edge training that denied you, the
	// same defect the harness side had.
	TypeFreePlay       GameType = "free_play"
	TypeEdgeTraining   GameType = "edge_training"
	TypeDenial         GameType = "denial"
	TypeOrgasmControl  GameType = "orgasm_control"
	TypePatternPlay    GameType = "pattern_play"
	TypeEndurance      GameType = "endurance"
	TypeIntensity      GameType = "intensity"
	TypeRuination      GameType = "ruination"
	TypeMultipleOrgasm GameType = "multiple_orgasm"
	TypeCustom         GameType = "custom"
)

// OrgasmPenalty is what an orgasm costs in a game that did not want one.
//
// These four values were set by every preset from the beginning and read by
// nothing: AddOrgasm counted the orgasm and applied a score penalty when
// UseScoring happened to be on, and the configured consequence was never
// consulted at all. An orgasm in edge training cost exactly nothing.
type OrgasmPenaltyKind string

const (
	// PenaltyNone counts the orgasm and does nothing else. Free play and
	// ruination rely on it: an orgasm there is the point, not a fault.
	PenaltyNone OrgasmPenaltyKind = "none"
	// PenaltyScore docks the score, which is all AddOrgasm ever did.
	//
	// IT IS INERT IN PRACTICE. The deduction is gated behind
	// Config.UseScoring, and no preset sets UseScoring — including
	// orgasm_control, the only preset that asks for this penalty. So an
	// unpermitted orgasm there currently costs nothing. Turning scoring on
	// changes behaviour across every game, so it is left as a decision
	// rather than made here. See TestScorePenaltyIsInertWhileScoringIsOff.
	PenaltyScore OrgasmPenaltyKind = "penalty"
	// PenaltyResetProgress clears what was earned. The orgasm COUNT
	// survives: it is a record of what happened, not progress toward a
	// goal, and wiping it would make a second orgasm look like the first.
	PenaltyResetProgress OrgasmPenaltyKind = "reset_progress"
	// PenaltyEndGame ends the game as a defeat.
	PenaltyEndGame OrgasmPenaltyKind = "end_game"
)

// orgasmPenaltyOf resolves a config's penalty. Empty means none, because
// the "easy" preset never set one and empty has to mean something; any
// other unrecognised value is rejected by validateConfig rather than
// quietly treated as none, since that silence is how this field went
// unnoticed for so long.
func orgasmPenaltyOf(c GameConfig) OrgasmPenaltyKind {
	if c.OrgasmPenalty == "" {
		return PenaltyNone
	}
	return OrgasmPenaltyKind(c.OrgasmPenalty)
}

// GameOutcome represents the outcome of a game
type GameOutcome string

const (
	OutcomeIncomplete  GameOutcome = "incomplete"
	OutcomeVictory     GameOutcome = "victory"
	OutcomeDefeat      GameOutcome = "defeat"
	OutcomeTimeout     GameOutcome = "timeout"
	OutcomeSurrender   GameOutcome = "surrender"
	OutcomeError       GameOutcome = "error"
	OutcomeInterrupted GameOutcome = "interrupted"
)

// GameRule represents a game rule
type GameRule struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Enabled      bool          `json:"enabled"`
	Severity     string        `json:"severity"` // low, medium, high, critical
	Action       RuleAction    `json:"action"`
	Condition    RuleCondition `json:"condition"`
	CooldownMs   int64         `json:"cooldownMs"`
	MaxTriggers  int           `json:"maxTriggers"`
	TriggerCount int           `json:"triggerCount"`
}

// RuleAction represents the action to take when a rule is violated
type RuleAction string

const (
	RuleActionWarning            RuleAction = "warning"
	RuleActionPunishment         RuleAction = "punishment"
	RuleActionEndGame            RuleAction = "end_game"
	RuleActionResetProgress      RuleAction = "reset_progress"
	RuleActionIncreaseDifficulty RuleAction = "increase_difficulty"
	RuleActionAddTime            RuleAction = "add_time"
	RuleActionRemoveTime         RuleAction = "remove_time"
	RuleActionTriggerConsequence RuleAction = "trigger_consequence"
	RuleActionLog                RuleAction = "log"
	RuleActionIgnore             RuleAction = "ignore"
)

// RuleCondition represents the condition that triggers a rule
type RuleCondition struct {
	Type          ConditionType `json:"type"`
	Operator      string        `json:"operator"` // >, <, >=, <=, ==, !=
	Value         float64       `json:"value"`
	Threshold     float64       `json:"threshold"`
	DurationMs    int64         `json:"durationMs"`
	Count         int           `json:"count"`
	Parameter     string        `json:"parameter"`
	RequiredState string        `json:"requiredState"`
	Invert        bool          `json:"invert"`
}

// ConditionType represents the type of condition
type ConditionType string

const (
	ConditionMotionViolation  ConditionType = "motion_violation"
	ConditionFluidDetected    ConditionType = "fluid_detected"
	ConditionOrgasmDetected   ConditionType = "orgasm_detected"
	ConditionEdgeCount        ConditionType = "edge_count"
	ConditionTimeElapsed      ConditionType = "time_elapsed"
	ConditionIntensityReached ConditionType = "intensity_reached"
	ConditionPatternComplete  ConditionType = "pattern_complete"
	ConditionScoreReached     ConditionType = "score_reached"
	ConditionHealth           ConditionType = "health"
	ConditionCustom           ConditionType = "custom"
)

// ScoringSystem represents the scoring system
type ScoringSystem struct {
	PointsPerSecond     float64 `json:"pointsPerSecond"`
	PointsPerEdge       float64 `json:"pointsPerEdge"`
	PointsPerMinute     float64 `json:"pointsPerMinute"`
	PointsPerPattern    float64 `json:"pointsPerPattern"`
	PenaltyPerViolation float64 `json:"penaltyPerViolation"`
	PenaltyPerOrgasm    float64 `json:"penaltyPerOrgasm"`
	PenaltyPerFluid     float64 `json:"penaltyPerFluid"`
	BonusMultiplier     float64 `json:"bonusMultiplier"`
	StreakBonus         float64 `json:"streakBonus"`
	PerfectBonus        float64 `json:"perfectBonus"`
	UseStreaks          bool    `json:"useStreaks"`
	StreakThreshold     int     `json:"streakThreshold"`
}

// GameProgress represents game progress
type GameProgress struct {
	CurrentLevel      int     `json:"currentLevel"`
	TotalLevels       int     `json:"totalLevels"`
	CurrentStage      int     `json:"currentStage"`
	TotalStages       int     `json:"totalStages"`
	CompletionPercent float64 `json:"completionPercent"`
	EdgesAchieved     int     `json:"edgesAchieved"`
	EdgesTarget       int     `json:"edgesTarget"`
	TimeElapsedMs     int64   `json:"timeElapsedMs"`
	TimeRemainingMs   int64   `json:"timeRemainingMs"`
	Score             float64 `json:"score"`
	HighScore         float64 `json:"highScore"`
	CurrentStreak     int     `json:"currentStreak"`
	LongestStreak     int     `json:"longestStreak"`
	Violations        int     `json:"violations"`
	FluidDetections   int     `json:"fluidDetections"`
	OrgasmCount       int     `json:"orgasmCount"`
	PatternsCompleted int     `json:"patternsCompleted"`
	IsComplete        bool    `json:"isComplete"`
	CanContinue       bool    `json:"canContinue"`
}

// GameStatistics represents game statistics
type GameStatistics struct {
	TotalGamesPlayed    int            `json:"totalGamesPlayed"`
	TotalGamesCompleted int            `json:"totalGamesCompleted"`
	TotalVictories      int            `json:"totalVictories"`
	TotalDefeats        int            `json:"totalDefeats"`
	TotalTimePlayedMs   int64          `json:"totalTimePlayedMs"`
	TotalEdges          int            `json:"totalEdges"`
	TotalOrgasms        int            `json:"totalOrgasms"`
	TotalFluidMl        float64        `json:"totalFluidMl"`
	TotalViolations     int            `json:"totalViolations"`
	AverageScore        float64        `json:"averageScore"`
	AverageCompletion   float64        `json:"averageCompletion"`
	LongestStreak       int            `json:"longestStreak"`
	LongestSessionMs    int64          `json:"longestSessionMs"`
	GamesByType         map[string]int `json:"gamesByType"`
	GamesByMode         map[string]int `json:"gamesByMode"`
	GamesByDifficulty   map[string]int `json:"gamesByDifficulty"`
	LastGameTime        time.Time      `json:"lastGameTime"`
	FirstGameTime       time.Time      `json:"firstGameTime"`
}

// GameSession represents an active game session
type GameSession struct {
	ID              string         `json:"id"`
	GameID          string         `json:"gameId"`
	GameName        string         `json:"gameName"`
	GameType        GameType       `json:"gameType"`
	GameMode        GameMode       `json:"gameMode"`
	GameDifficulty  GameDifficulty `json:"gameDifficulty"`
	State           GameState      `json:"state"`
	Phase           GamePhase      `json:"phase"`
	Outcome         GameOutcome    `json:"outcome"`
	StartTime       time.Time      `json:"startTime"`
	EndTime         time.Time      `json:"endTime"`
	DurationMs      int64          `json:"durationMs"`
	Rules           []GameRule     `json:"rules"`
	Scoring         ScoringSystem  `json:"scoring"`
	Progress        GameProgress   `json:"progress"`
	Config          GameConfig     `json:"config"`
	PlayerID        string         `json:"playerId"`
	SessionID       string         `json:"sessionId"`
	IsNewGame       bool           `json:"isNewGame"`
	IsResumed       bool           `json:"isResumed"`
	ResumeTime      time.Time      `json:"resumeTime"`
	PauseCount      int            `json:"pauseCount"`
	PauseDurationMs int64          `json:"pauseDurationMs"`
	Notes           string         `json:"notes"`
}

// GameConfig represents game configuration
// GameConfig is a game's settings.
//
// AUDITED 2026-12-24, after toLower was found returning "" and silently
// disabling every preset, and EnableRules was found declared, set by all
// seven presets, and read by nothing. Twelve of these twenty-seven fields
// were in the same state. Each one below that nothing acts on is marked
// NOT READ, with what it would have to change if wired. A preset that sets
// a NOT READ field is writing documentation, not configuring a game.
//
// See TestTheDeadConfigInventoryIsCurrent, which pins the list.
type GameConfig struct {
	// Game settings
	GameType       GameType       `json:"gameType"`
	GameMode       GameMode       `json:"gameMode"`
	GameDifficulty GameDifficulty `json:"gameDifficulty"`
	GameName       string         `json:"gameName"`

	// Duration
	DurationMs          int64 `json:"durationMs"`
	UseInfiniteDuration bool  `json:"useInfiniteDuration"`

	// Targets
	TargetEdges     int     `json:"targetEdges"`
	TargetPatterns  int     `json:"targetPatterns"`
	TargetScore     float64 `json:"targetScore"`
	TargetIntensity float64 `json:"targetIntensity"`

	// Rules
	EnableRules  bool `json:"enableRules"`
	AllowOrgasms bool `json:"allowOrgasms"`
	// OrgasmPenalty is what an orgasm costs in a game that did not want
	// one: one of the OrgasmPenaltyKind values, enforced by AddOrgasm.
	// Empty means none. An unrecognised value is refused by
	// validateConfig rather than defaulted, because a typo that silently
	// means "no consequence" is the failure this field already had — it
	// was set by all seven presets and read by nothing until 2026-12-24.
	OrgasmPenalty string `json:"orgasmPenalty"`

	// Difficulty modifiers
	//
	// IntensityMultiplier: WRITE-ONLY. The only code touching it is
	// RuleActionIncreaseDifficulty, which multiplies it by 1.1; nothing ever
	// reads the product to scale anything. It accumulates and is never
	// applied, so the "easy" preset's 0.50 halves nothing and endurance's
	// 1.50 raises nothing — a preset's intensity figure is decorative.
	// Wiring it needs care in one direction: 1.2 and 1.5 multiplied into a
	// level would exceed full scale.
	IntensityMultiplier float64 `json:"intensityMultiplier"`

	// Scoring
	UseScoring    bool          `json:"useScoring"`
	ScoringSystem ScoringSystem `json:"scoringSystem"`

	// Behavior
	AutoStart bool `json:"autoStart"`

	// Consequences
	//
	// EnableConsequences: NOT READ. A ConsequenceDirector is constructed in
	// cmd/server and runs, but it never consults the game's config, so a
	// game cannot turn consequences off.
	EnableConsequences bool `json:"enableConsequences"`

	// Custom data
	//
	// NOT READ. An escape hatch nothing opens.
}

// DefaultGameConfig returns a default game configuration
func DefaultGameConfig() GameConfig {
	return GameConfig{
		GameType:       TypeEdgeTraining,
		GameMode:       ModeSinglePlayer,
		GameDifficulty: DifficultyNormal,

		DurationMs:          3600000, // 1 hour
		UseInfiniteDuration: false,

		TargetEdges:     10,
		TargetPatterns:  5,
		TargetScore:     1000.0,
		TargetIntensity: 80.0,

		EnableRules:   true,
		AllowOrgasms:  false,
		OrgasmPenalty: "reset_progress",

		IntensityMultiplier: 1.0,

		UseScoring:    true,
		ScoringSystem: DefaultScoringSystem(),

		EnableConsequences: true,
	}
}

// DefaultScoringSystem returns a default scoring system
func DefaultScoringSystem() ScoringSystem {
	return ScoringSystem{
		PointsPerSecond:     0.1,
		PointsPerEdge:       100.0,
		PointsPerMinute:     10.0,
		PointsPerPattern:    50.0,
		PenaltyPerViolation: -50.0,
		PenaltyPerOrgasm:    -200.0,
		PenaltyPerFluid:     -10.0,
		BonusMultiplier:     1.0,
		StreakBonus:         10.0,
		PerfectBonus:        500.0,
		UseStreaks:          true,
		StreakThreshold:     3,
	}
}

// =============================================================================
// Game Configuration Presets
// =============================================================================

// GetGameConfigPreset returns a game configuration preset
func GetGameConfigPreset(presetName string) GameConfig {
	presetName = toLower(presetName)

	switch presetName {
	case "edgetraining", "edge_training":
		return GameConfig{
			GameType:            TypeEdgeTraining,
			GameMode:            ModeSinglePlayer,
			GameDifficulty:      DifficultyNormal,
			DurationMs:          3600000,
			TargetEdges:         15,
			TargetScore:         1500.0,
			IntensityMultiplier: 1.0,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        true,
			AllowOrgasms:       false,
			OrgasmPenalty:      "end_game",
		}
	case "denial", "denial_training":
		return GameConfig{
			GameType:            TypeDenial,
			GameMode:            ModeSinglePlayer,
			GameDifficulty:      DifficultyHard,
			DurationMs:          7200000, // 2 hours
			TargetEdges:         20,
			TargetScore:         2000.0,
			IntensityMultiplier: 0.8,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        true,
			AllowOrgasms:       false,
			OrgasmPenalty:      "reset_progress",
		}
	case "orgasmcontrol", "orgasm_control":
		return GameConfig{
			GameType:            TypeOrgasmControl,
			GameMode:            ModeSinglePlayer,
			GameDifficulty:      DifficultyExpert,
			DurationMs:          1800000, // 30 minutes
			TargetPatterns:      10,
			TargetScore:         500.0,
			IntensityMultiplier: 1.2,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        true,
			AllowOrgasms:       true,
			OrgasmPenalty:      "penalty",
		}
	case "endurance", "endurance_test":
		return GameConfig{
			GameType:            TypeEndurance,
			GameMode:            ModeEndurance,
			GameDifficulty:      DifficultyExpert,
			DurationMs:          3600000,
			UseInfiniteDuration: true,
			TargetEdges:         50,
			IntensityMultiplier: 1.5,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        true,
			AllowOrgasms:       false,
			OrgasmPenalty:      "end_game",
		}
	case "ruination", "ruin":
		return GameConfig{
			GameType:            TypeRuination,
			GameMode:            ModeSinglePlayer,
			GameDifficulty:      DifficultyExpert,
			DurationMs:          1800000,
			TargetEdges:         10,
			TargetScore:         500.0,
			IntensityMultiplier: 1.0,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        false,
			AllowOrgasms:       true,
			OrgasmPenalty:      "none",
		}
	case "free_play", "freeplay", "free":
		// Open play. Nothing to win, nothing to lose, nothing withheld: the
		// ceiling is full and release is allowed, because the point of free
		// play is that the user's own goal is the goal.
		//
		// Deliberately NOT reachable from the default branch — an
		// unrecognised preset name must not silently drop every limit.
		return GameConfig{
			GameType:            TypeFreePlay,
			GameMode:            ModeSinglePlayer,
			GameDifficulty:      DifficultyNormal,
			UseInfiniteDuration: true,
			IntensityMultiplier: 1.0,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        false,
			AllowOrgasms:       true,
			OrgasmPenalty:      "none",
		}
	case "easy":
		return GameConfig{
			GameType:            TypeEdgeTraining,
			GameMode:            ModeTraining,
			GameDifficulty:      DifficultyBeginner,
			DurationMs:          1800000,
			TargetEdges:         5,
			IntensityMultiplier: 0.5,
			// Stated rather than inherited: an unlisted bool is false, which
			// would run no consequences at all. See TestEveryPresetStatesWhetherConsequencesRun.
			EnableConsequences: true,
			EnableRules:        false,
			AllowOrgasms:       false,
			OrgasmPenalty:      string(PenaltyNone),
		}
	default:
		return DefaultGameConfig()
	}
}

// =============================================================================
// Game Director Agent
// =============================================================================

// GameDirector manages game sessions and orchestration
type GameDirector struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	defaultConfig GameConfig

	// State
	currentSession   *GameSession
	previousSessions []GameSession
	activeSessions   map[string]*GameSession

	// Game library
	availableGames map[string]GameConfig
	gamePresets    map[string]GameConfig

	// Statistics
	stats GameStatistics

	// warmupCancel closes when the director stops, so a warmup goroutine does
	// not outlive it. An uncancellable sleep is the bug fixed in f693ff4 for
	// MotionJudge; same shape here.
	warmupCancel chan struct{}

	// State tracking
	isReady  bool
	isLoaded bool

	// Counters
	sessionCounter int
	gameCounter    int
}

// NewGameDirector creates a new GameDirector
func NewGameDirector() *GameDirector {
	director := &GameDirector{
		BaseAgent: core.NewBaseAgent(
			"game_director",
			"Game Director",
			"Manages game sessions, rules, scoring, and progression",
		),
		defaultConfig:  DefaultGameConfig(),
		activeSessions: make(map[string]*GameSession),
		availableGames: make(map[string]GameConfig),
		gamePresets:    make(map[string]GameConfig),
		stats: GameStatistics{
			GamesByType:       make(map[string]int),
			GamesByMode:       make(map[string]int),
			GamesByDifficulty: make(map[string]int),
		},
		isReady:  false,
		isLoaded: false,
	}

	// Set agent properties
	config := director.GetConfig()
	config.Priority = core.AgentPriorityHighest
	config.Enabled = true
	config.AutoStart = true
	director.SetConfig(config)

	// Load game library
	director.loadGameLibrary()

	return director
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (d *GameDirector) Initialize(config core.AgentConfig) error {
	if err := d.BaseAgent.Initialize(config); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.activeSessions = make(map[string]*GameSession)
	d.previousSessions = make([]GameSession, 0)
	d.currentSession = nil
	d.isReady = false
	d.isLoaded = false

	// Load game library
	d.loadGameLibrary()

	// Set up message handlers
	d.setupMessageHandlers()

	d.LogInfo("GameDirector initialized")
	return nil
}

// Start starts the agent
func (d *GameDirector) Start() error {
	d.mu.Lock()
	if d.warmupCancel == nil {
		d.warmupCancel = make(chan struct{})
	}
	d.mu.Unlock()

	if err := d.BaseAgent.Start(); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.isReady = true
	d.isLoaded = true

	d.LogInfo("GameDirector started - game management active")
	return nil
}

// Stop stops the agent
func (d *GameDirector) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	// End all active sessions
	for id, session := range d.activeSessions {
		if session.State == GameStateRunning || session.State == GameStatePaused {
			// Lock-free internal: we already hold d.mu.
			if err := d.endGame(id, OutcomeInterrupted); err != nil {
				d.LogError(fmt.Sprintf("ending session %s during stop: %v", id, err))
			}
		}
	}

	// Release any warmup goroutine before the agent goes down.
	if d.warmupCancel != nil {
		close(d.warmupCancel)
		d.warmupCancel = nil
	}

	d.activeSessions = make(map[string]*GameSession)
	d.currentSession = nil
	d.isReady = false

	return d.BaseAgent.Stop()
}

// =============================================================================
// Game Library
// =============================================================================

func (d *GameDirector) loadGameLibrary() {
	// Edge training games
	d.gamePresets["edge_basics"] = GetGameConfigPreset("edgetraining")
	d.gamePresets["edge_mastery"] = GameConfig{
		GameType:            TypeEdgeTraining,
		GameName:            "Edge Mastery",
		GameMode:            ModeSinglePlayer,
		GameDifficulty:      DifficultyHard,
		DurationMs:          3600000,
		TargetEdges:         25,
		IntensityMultiplier: 1.2,
		OrgasmPenalty:       "end_game",
	}

	// Denial games
	d.gamePresets["denial_30min"] = GameConfig{
		GameType:            TypeDenial,
		GameName:            "30 Minute Denial",
		GameMode:            ModeEndurance,
		GameDifficulty:      DifficultyNormal,
		DurationMs:          1800000,
		UseInfiniteDuration: false,
		TargetEdges:         5,
		AllowOrgasms:        false,
		OrgasmPenalty:       "reset_progress",
	}

	d.gamePresets["denial_forever"] = GameConfig{
		GameType:            TypeDenial,
		GameName:            "Forever Denial",
		GameMode:            ModeEndurance,
		GameDifficulty:      DifficultyExpert,
		UseInfiniteDuration: true,
		TargetEdges:         100,
		AllowOrgasms:        false,
		OrgasmPenalty:       "reset_progress",
	}

	// Orgasm control games
	d.gamePresets["orgasm_allowed"] = GameConfig{
		GameType:       TypeOrgasmControl,
		GameName:       "Orgasm Allowed",
		GameMode:       ModeSinglePlayer,
		GameDifficulty: DifficultyNormal,
		DurationMs:     3600000,
		TargetPatterns: 10,
		AllowOrgasms:   true,
		OrgasmPenalty:  "none",
	}

	d.gamePresets["orgasm_forbidden"] = GameConfig{
		GameType:       TypeOrgasmControl,
		GameName:       "Orgasm Forbidden",
		GameMode:       ModeSinglePlayer,
		GameDifficulty: DifficultyHard,
		DurationMs:     1800000,
		TargetPatterns: 5,
		AllowOrgasms:   false,
		OrgasmPenalty:  "end_game",
	}

	// Pattern games
	d.gamePresets["pattern_basic"] = GameConfig{
		GameType:       TypePatternPlay,
		GameName:       "Basic Patterns",
		GameMode:       ModeTraining,
		GameDifficulty: DifficultyBeginner,
		DurationMs:     1800000,
		TargetPatterns: 10,
	}

	d.gamePresets["pattern_advanced"] = GameConfig{
		GameType:       TypePatternPlay,
		GameName:       "Advanced Patterns",
		GameMode:       ModeChallenge,
		GameDifficulty: DifficultyExpert,
		DurationMs:     3600000,
		TargetPatterns: 20,
	}

	// Endurance games
	d.gamePresets["endurance_1hr"] = GameConfig{
		GameType:            TypeEndurance,
		GameName:            "1 Hour Endurance",
		GameMode:            ModeEndurance,
		GameDifficulty:      DifficultyHard,
		DurationMs:          3600000,
		TargetEdges:         20,
		IntensityMultiplier: 1.5,
	}

	d.gamePresets["endurance_marathon"] = GameConfig{
		GameType:            TypeEndurance,
		GameName:            "Marathon",
		GameMode:            ModeEndurance,
		GameDifficulty:      DifficultyExpert,
		UseInfiniteDuration: true,
		TargetEdges:         100,
		IntensityMultiplier: 1.8,
	}

	// Ruination games
	d.gamePresets["ruin_guaranteed"] = GameConfig{
		GameType:       TypeRuination,
		GameName:       "Guaranteed Ruin",
		GameMode:       ModeSinglePlayer,
		GameDifficulty: DifficultyNormal,
		DurationMs:     1800000,
		AllowOrgasms:   true,
		OrgasmPenalty:  "none",
		TargetPatterns: 5,
	}

	d.gamePresets["ruin_messy"] = GameConfig{
		GameType:            TypeRuination,
		GameName:            "Messy Ruin",
		GameMode:            ModeSinglePlayer,
		GameDifficulty:      DifficultyHard,
		DurationMs:          3600000,
		AllowOrgasms:        true,
		OrgasmPenalty:       "none",
		TargetPatterns:      10,
		IntensityMultiplier: 1.2,
	}

	// Multiple orgasm games
	d.gamePresets["multiple_5"] = GameConfig{
		GameType:       TypeMultipleOrgasm,
		GameName:       "5 Orgasms",
		GameMode:       ModeChallenge,
		GameDifficulty: DifficultyExpert,
		DurationMs:     3600000,
		AllowOrgasms:   true,
		OrgasmPenalty:  "none",
		TargetScore:    500.0,
	}

	d.gamePresets["multiple_10"] = GameConfig{
		GameType:       TypeMultipleOrgasm,
		GameName:       "10 Orgasms",
		GameMode:       ModeChallenge,
		GameDifficulty: DifficultyExpert,
		DurationMs:     7200000,
		AllowOrgasms:   true,
		OrgasmPenalty:  "none",
		TargetScore:    1000.0,
	}

	d.isLoaded = true
	d.LogInfo(fmt.Sprintf("Loaded %d game presets", len(d.gamePresets)))
}

// =============================================================================
// Game Session Management
// =============================================================================

// CreateGame creates a new game session
func (d *GameDirector) CreateGame(gameConfig GameConfig) (*GameSession, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.createGameLocked(gameConfig)
}

// createGameLocked is CreateGame with the lock already held. RestartGame
// holds d.mu while it looks the old session up and called the public method,
// which locks d.mu again; sync.RWMutex is not reentrant, so restarting any
// game hung outright.
func (d *GameDirector) createGameLocked(gameConfig GameConfig) (*GameSession, error) {
	if !d.isReady {
		return nil, fmt.Errorf("game director not ready")
	}

	// Apply defaults
	if gameConfig.GameType == "" {
		gameConfig.GameType = d.defaultConfig.GameType
	}
	if gameConfig.GameMode == "" {
		gameConfig.GameMode = d.defaultConfig.GameMode
	}
	if gameConfig.GameDifficulty == "" {
		gameConfig.GameDifficulty = d.defaultConfig.GameDifficulty
	}

	// Validate
	if err := d.validateConfig(gameConfig); err != nil {
		return nil, err
	}

	// Generate session ID
	sessionID := d.generateSessionID()
	gameID := string(gameConfig.GameType) + "_" + string(gameConfig.GameMode) + "_" + sessionID

	// Create session
	session := &GameSession{
		ID:             sessionID,
		GameID:         gameID,
		GameName:       gameConfig.GameName,
		GameType:       gameConfig.GameType,
		GameMode:       gameConfig.GameMode,
		GameDifficulty: gameConfig.GameDifficulty,
		State:          GameStateIdle,
		Phase:          PhasePreparation,
		Outcome:        OutcomeIncomplete,
		StartTime:      time.Now(),
		Config:         gameConfig,
		Rules:          d.createRules(gameConfig),
		Scoring:        d.createScoringSystem(gameConfig),
		Progress: GameProgress{
			CurrentLevel:    1,
			TotalLevels:     d.getTotalLevels(gameConfig),
			CurrentStage:    1,
			TotalStages:     1,
			EdgesTarget:     gameConfig.TargetEdges,
			TimeRemainingMs: gameConfig.DurationMs,
		},
		PlayerID:   "default",
		IsNewGame:  true,
		PauseCount: 0,
	}

	// Calculate target time
	if gameConfig.UseInfiniteDuration {
		session.Progress.TimeRemainingMs = -1
	} else {
		session.Progress.TimeRemainingMs = gameConfig.DurationMs
	}

	// Store session
	d.activeSessions[sessionID] = session
	d.currentSession = session

	// Update statistics
	d.stats.TotalGamesPlayed++
	d.stats.GamesByType[string(gameConfig.GameType)]++
	d.stats.GamesByMode[string(gameConfig.GameMode)]++
	d.stats.GamesByDifficulty[string(gameConfig.GameDifficulty)]++

	if d.stats.FirstGameTime.IsZero() {
		d.stats.FirstGameTime = time.Now()
	}
	d.stats.LastGameTime = time.Now()

	d.emitGameCreated(*session)
	d.LogInfo(fmt.Sprintf("Game created: %s (%s)", sessionID, gameConfig.GameName))

	return session, nil
}

// StartGame starts a game session
func (d *GameDirector) StartGame(sessionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	if session.State == GameStateRunning || session.State == GameStateStarting {
		return fmt.Errorf("game already started")
	}

	// The hardware can only serve one session. Refuse a second concurrent
	// start rather than letting two sessions drive the engine at once.
	for id, other := range d.activeSessions {
		if id == sessionID {
			continue
		}
		if other.State == GameStateRunning || other.State == GameStateStarting {
			return fmt.Errorf("another session is already running: %s", id)
		}
	}

	if session.State == GameStateGameOver || session.State == GameStateVictory || session.State == GameStateDefeat {
		return fmt.Errorf("game already ended")
	}

	// Reset progress if this is a new game
	if session.IsNewGame {
		d.resetProgress(session)
		session.IsNewGame = false
	}

	// Start the game
	// Running, not Starting. runWarmupPhase below waits 30s and then checks
	// "State == GameStateRunning && Phase == PhaseWarmup" before advancing the
	// phase, so Running with PhaseWarmup is the state this function was always
	// meant to produce. Starting was assigned here and consumed nowhere: the
	// only other assignment of Running in this file is inside ResumeGame, so a
	// started game never reached Running, PauseGame always answered "game not
	// running", and the warmup phase never advanced either.
	session.State = GameStateRunning
	session.Phase = PhaseWarmup
	session.StartTime = time.Now()

	// Start warmup phase
	if d.warmupCancel == nil {
		d.warmupCancel = make(chan struct{})
	}
	go d.runWarmupPhase(session, d.warmupCancel)

	// Emit event
	d.emitGameStarted(*session)
	d.LogInfo(fmt.Sprintf("Game started: %s", sessionID))

	return nil
}

// runWarmupPhase runs the warmup phase
func (d *GameDirector) runWarmupPhase(session *GameSession, cancel <-chan struct{}) {
	// Warmup lasts 30 seconds
	warmupDuration := 30 * time.Second

	select {
	case <-time.After(warmupDuration):
	case <-cancel:
		return
	}

	d.mu.Lock()
	// Transition to main phase
	if session.State == GameStateRunning && session.Phase == PhaseWarmup {
		session.Phase = PhaseMainGame
		d.emitGamePhaseChanged(*session, PhaseMainGame)
		d.LogInfo(fmt.Sprintf("Game %s: Phase changed to %s", session.ID, PhaseMainGame))
	}
	d.mu.Unlock()
}

// PauseGame pauses a game session
func (d *GameDirector) PauseGame(sessionID string, manual bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	if session.State != GameStateRunning {
		return fmt.Errorf("game not running")
	}

	// Pause the game
	session.State = GameStatePaused
	session.PauseCount++

	// Record pause start time (simplified)
	if manual {
		session.PauseDurationMs += 5000 // Assume 5 seconds for manual pause
	}

	// Emit event
	d.emitGamePaused(*session)
	d.LogInfo(fmt.Sprintf("Game paused: %s", sessionID))

	return nil
}

// ResumeGame resumes a paused game session
func (d *GameDirector) ResumeGame(sessionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	if session.State != GameStatePaused {
		return fmt.Errorf("game not paused")
	}

	// Resume the game
	session.State = GameStateRunning
	session.Phase = PhaseMainGame
	session.IsResumed = true
	session.ResumeTime = time.Now()

	// Adjust time remaining
	if !session.Config.UseInfiniteDuration && session.Progress.TimeRemainingMs > 0 {
		// Don't subtract pause time from remaining (time still passes)
	}

	// Emit event
	d.emitGameResumed(*session)
	d.LogInfo(fmt.Sprintf("Game resumed: %s", sessionID))

	return nil
}

// EndGame ends a game session
func (d *GameDirector) EndGame(sessionID string, outcome GameOutcome) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.endGame(sessionID, outcome)
}

// endGame ends a session. The caller must hold d.mu.
//
// Split out because Stop() holds the lock while ending every active session:
// sync.RWMutex is not reentrant, so calling the public EndGame from there
// deadlocked. It was unreachable only because no session ever reached
// GameStateRunning, so Stop's loop body never ran.
func (d *GameDirector) endGame(sessionID string, outcome GameOutcome) error {
	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	if session.State == GameStateGameOver || session.State == GameStateVictory || session.State == GameStateDefeat {
		return fmt.Errorf("game already ended")
	}

	// End the game
	session.EndTime = time.Now()
	session.DurationMs = session.EndTime.Sub(session.StartTime).Milliseconds()
	session.State = GameStateEnding
	session.Outcome = outcome

	// Update statistics
	d.updateGameEndStats(session)

	// Determine final state
	switch outcome {
	case OutcomeVictory:
		session.State = GameStateVictory
		d.emitGameVictory(*session)
	case OutcomeDefeat:
		session.State = GameStateDefeat
		d.emitGameDefeat(*session)
	default:
		session.State = GameStateGameOver
		d.emitGameEnded(*session)
	}

	// Move to previous sessions
	d.previousSessions = append(d.previousSessions, *session)
	delete(d.activeSessions, sessionID)

	if d.currentSession != nil && d.currentSession.ID == sessionID {
		d.currentSession = nil
	}

	d.LogInfo(fmt.Sprintf("Game ended: %s with outcome: %s", sessionID, outcome))

	return nil
}

// RestartGame restarts a game session
func (d *GameDirector) RestartGame(sessionID string) (*GameSession, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Find the session (could be active or previous)
	var session *GameSession

	if s, ok := d.activeSessions[sessionID]; ok {
		session = s
	} else {
		// Search previous sessions
		for i := range d.previousSessions {
			if d.previousSessions[i].ID == sessionID {
				// Create a copy
				s := d.previousSessions[i]
				session = &s
				break
			}
		}
	}

	if session == nil {
		return nil, fmt.Errorf("game session not found: %s", sessionID)
	}

	// Create new session with same config. Locked variant: d.mu is already
	// held here.
	newSession, err := d.createGameLocked(session.Config)
	if err != nil {
		return nil, err
	}

	// Copy some state
	newSession.GameName = session.GameName

	// Emit restart
	d.emitGameRestarted(*newSession)

	return newSession, nil
}

// =============================================================================
// Game State Management
// =============================================================================

// GetGame returns a game session by ID
func (d *GameDirector) GetGame(sessionID string) (*GameSession, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	session, ok := d.activeSessions[sessionID]
	if ok {
		return session, true
	}

	// Check previous sessions
	for _, s := range d.previousSessions {
		if s.ID == sessionID {
			return &s, true
		}
	}

	return nil, false
}

// GetCurrentGame returns the current active game
// snapshotLocked returns a copy of a session safe to use without d.mu.
// Rules is copied too, since it is the only slice a caller is likely to walk
// while the engine mutates it. The caller must hold d.mu.
func (d *GameDirector) snapshotLocked(s *GameSession) GameSession {
	out := *s
	if s.Rules != nil {
		out.Rules = append([]GameRule(nil), s.Rules...)
	}
	return out
}

// GetCurrentGameSnapshot returns a copy of the current session. Callers that
// hand a session to another goroutine (an HTTP encoder, say) must use this
// rather than GetCurrentGame, which returns the live pointer.
func (d *GameDirector) GetCurrentGameSnapshot() (GameSession, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.currentSession == nil {
		return GameSession{}, false
	}
	return d.snapshotLocked(d.currentSession), true
}

// GetGameSnapshot returns a copy of one session.
func (d *GameDirector) GetGameSnapshot(sessionID string) (GameSession, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if s, ok := d.activeSessions[sessionID]; ok {
		return d.snapshotLocked(s), true
	}
	for i := range d.previousSessions {
		if d.previousSessions[i].ID == sessionID {
			return d.snapshotLocked(&d.previousSessions[i]), true
		}
	}
	return GameSession{}, false
}

// IsSessionActive reports whether a session is in activeSessions.
func (d *GameDirector) IsSessionActive(sessionID string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	_, ok := d.activeSessions[sessionID]
	return ok
}

func (d *GameDirector) GetCurrentGame() *GameSession {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return d.currentSession
}

// GetAllActiveGames returns all active games
func (d *GameDirector) GetAllActiveGames() map[string]*GameSession {
	d.mu.RLock()
	defer d.mu.RUnlock()

	games := make(map[string]*GameSession)
	for id, session := range d.activeSessions {
		games[id] = session
	}
	return games
}

// GetGameHistory returns game history
func (d *GameDirector) GetGameHistory(limit int) []GameSession {
	d.mu.RLock()
	defer d.mu.RUnlock()

	// Return previous sessions in reverse order (newest first)
	sessions := make([]GameSession, 0)
	start := 0
	if limit > 0 && len(d.previousSessions) > limit {
		start = len(d.previousSessions) - limit
	}

	for i := len(d.previousSessions) - 1; i >= start; i-- {
		sessions = append(sessions, d.previousSessions[i])
	}

	return sessions
}

// SetCurrentGame sets the current game
func (d *GameDirector) SetCurrentGame(sessionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	d.currentSession = session
	return nil
}

// =============================================================================
// Progress Management
// =============================================================================

// UpdateProgress updates the game progress
func (d *GameDirector) UpdateProgress(sessionID string, updateFunc func(*GameProgress)) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	// Apply update
	updateFunc(&session.Progress)

	// Check for completion
	d.checkCompletion(session)

	// Emit progress update
	d.emitProgressUpdated(*session)

	return nil
}

// AddEdge adds an edge to the progress
func (d *GameDirector) AddEdge(sessionID string) error {
	return d.UpdateProgress(sessionID, func(progress *GameProgress) {
		progress.EdgesAchieved++
		progress.CurrentStreak++

		// Update score
		if d.activeSessions[sessionID].Config.UseScoring {
			scoring := d.activeSessions[sessionID].Scoring
			edgePoints := scoring.PointsPerEdge

			// Streak bonus
			if scoring.UseStreaks && progress.CurrentStreak >= scoring.StreakThreshold {
				streakBonus := scoring.StreakBonus * float64(progress.CurrentStreak-scoring.StreakThreshold+1)
				edgePoints += streakBonus
			}

			progress.Score += edgePoints

			// Update longest streak
			if progress.CurrentStreak > progress.LongestStreak {
				progress.LongestStreak = progress.CurrentStreak
			}
		}

		// Update completion
		if progress.EdgesTarget > 0 {
			progress.CompletionPercent = float64(progress.EdgesAchieved) / float64(progress.EdgesTarget) * 100
		}
	})
}

// AddPatternComplete adds a completed pattern
func (d *GameDirector) AddPatternComplete(sessionID string) error {
	return d.UpdateProgress(sessionID, func(progress *GameProgress) {
		progress.PatternsCompleted++

		// Update score
		if d.activeSessions[sessionID].Config.UseScoring {
			progress.Score += d.activeSessions[sessionID].Scoring.PointsPerPattern
		}
	})
}

// AddViolation adds a violation to the progress
func (d *GameDirector) AddViolation(sessionID string) error {
	return d.UpdateProgress(sessionID, func(progress *GameProgress) {
		progress.Violations++
		progress.CurrentStreak = 0

		// Update score
		if d.activeSessions[sessionID].Config.UseScoring {
			progress.Score += d.activeSessions[sessionID].Scoring.PenaltyPerViolation
		}
	})
}

// AddFluidDetection adds a fluid detection
func (d *GameDirector) AddFluidDetection(sessionID string, volumeMl float64) error {
	return d.UpdateProgress(sessionID, func(progress *GameProgress) {
		progress.FluidDetections++

		// Update score
		if d.activeSessions[sessionID].Config.UseScoring {
			penalty := d.activeSessions[sessionID].Scoring.PenaltyPerFluid * volumeMl
			progress.Score += penalty
		}
	})
}

// AddOrgasm adds an orgasm event
func (d *GameDirector) AddOrgasm(sessionID string, volumeMl float64) error {
	var endGame bool

	err := d.UpdateProgress(sessionID, func(progress *GameProgress) {
		session := d.activeSessions[sessionID]
		progress.OrgasmCount++
		progress.CurrentStreak = 0

		switch orgasmPenaltyOf(session.Config) {
		case PenaltyNone:
			// Counted, and nothing else. An orgasm here is not a fault.

		case PenaltyScore:
			if session.Config.UseScoring {
				penalty := session.Scoring.PenaltyPerOrgasm
				if session.Config.AllowOrgasms {
					// If allowed, less penalty
					penalty *= 0.5
				}
				progress.Score += penalty
			}

		case PenaltyResetProgress:
			// resetProgress replaces the whole Progress struct, which would
			// erase the orgasm just counted. The count is a record of what
			// happened rather than progress toward a goal, so it is carried
			// across — without it a second orgasm looks like the first.
			count := progress.OrgasmCount
			d.resetProgress(session)
			session.Progress.OrgasmCount = count

		case PenaltyEndGame:
			// NOT called here. UpdateProgress holds d.mu across this
			// callback and EndGame takes it, so ending from inside would
			// deadlock. Flagged and done once the lock is released.
			endGame = true
		}
	})
	if err != nil {
		return err
	}

	if endGame {
		go func() {
			if err := d.EndGame(sessionID, OutcomeDefeat); err != nil {
				d.LogWarning(fmt.Sprintf("orgasm penalty could not end game %s: %v", sessionID, err))
			}
		}()
	}
	return nil
}

// UpdateTime updates the game time
func (d *GameDirector) UpdateTime(sessionID string, elapsedMs int64) error {
	return d.UpdateProgress(sessionID, func(progress *GameProgress) {
		progress.TimeElapsedMs += elapsedMs

		// Update time remaining
		if !d.activeSessions[sessionID].Config.UseInfiniteDuration {
			progress.TimeRemainingMs -= elapsedMs
			if progress.TimeRemainingMs < 0 {
				progress.TimeRemainingMs = 0
			}
		}

		// Update score
		if d.activeSessions[sessionID].Config.UseScoring {
			progress.Score += d.activeSessions[sessionID].Scoring.PointsPerSecond * float64(elapsedMs) / 1000.0
		}
	})
}

// =============================================================================
// Completion Checking
// =============================================================================

func (d *GameDirector) checkCompletion(session *GameSession) {
	if session.State != GameStateRunning {
		return
	}

	progress := &session.Progress
	config := session.Config

	// Check time limit
	if !config.UseInfiniteDuration && progress.TimeRemainingMs <= 0 {
		// Time's up
		outcome := OutcomeTimeout
		if progress.CompletionPercent >= 100 || progress.Score >= config.TargetScore {
			outcome = OutcomeVictory
		}

		go func() {
			d.EndGame(session.ID, outcome)
		}()
		return
	}

	// Check edge target
	if config.TargetEdges > 0 && progress.EdgesAchieved >= config.TargetEdges {
		go func() {
			d.EndGame(session.ID, OutcomeVictory)
		}()
		return
	}

	// Check pattern target
	if config.TargetPatterns > 0 && progress.PatternsCompleted >= config.TargetPatterns {
		go func() {
			d.EndGame(session.ID, OutcomeVictory)
		}()
		return
	}

	// Check score target
	if config.TargetScore > 0 && progress.Score >= config.TargetScore {
		go func() {
			d.EndGame(session.ID, OutcomeVictory)
		}()
		return
	}

	// An orgasm in a game that did not want one.
	//
	// This used to end the game as a defeat unconditionally, which
	// overrode OrgasmPenalty entirely: denial asks for reset_progress and
	// easy asks for none, and both were ended anyway. The two values that
	// happened to work — edge training and endurance, both end_game — only
	// agreed with the hardcoded behaviour by coincidence.
	//
	// AllowOrgasms says an orgasm is a fault here; OrgasmPenalty says what
	// the fault costs. Only end_game ends the game, and AddOrgasm has
	// already applied whatever else was asked for.
	if !config.AllowOrgasms && progress.OrgasmCount > 0 &&
		orgasmPenaltyOf(config) == PenaltyEndGame {
		go func() {
			d.EndGame(session.ID, OutcomeDefeat)
		}()
		return
	}
}

// =============================================================================
// Rule Management
// =============================================================================

func (d *GameDirector) createRules(config GameConfig) []GameRule {
	rules := make([]GameRule, 0)

	// EnableRules was declared, set by every preset, and read by nothing:
	// these rules were appended unconditionally. Free play came back from
	// the API carrying three enforced rules, rule_edge_target among them —
	// an edge target in a game with no targets.
	if !config.EnableRules {
		return rules
	}

	// Motion violation rule
	rules = append(rules, GameRule{
		ID:          "rule_motion_violation",
		Name:        "No Motion Allowed",
		Description: "Motion violations result in penalties",
		Enabled:     true,
		Severity:    "medium",
		Action:      RuleActionPunishment,
		Condition: RuleCondition{
			Type:      ConditionMotionViolation,
			Operator:  ">=",
			Threshold: 1,
			Count:     1,
		},
		CooldownMs:  5000,
		MaxTriggers: -1, // Unlimited
	})

	// Orgasm rule
	if !config.AllowOrgasms {
		rules = append(rules, GameRule{
			ID:          "rule_no_orgasm",
			Name:        "No Orgasm Allowed",
			Description: "Orgasm is not permitted",
			Enabled:     true,
			Severity:    "critical",
			Action:      RuleActionEndGame,
			Condition: RuleCondition{
				Type:  ConditionOrgasmDetected,
				Count: 1,
			},
			CooldownMs:  0,
			MaxTriggers: 1,
		})
	}

	// Fluid detection rule
	rules = append(rules, GameRule{
		ID:          "rule_fluid_penalty",
		Name:        "Fluid Penalty",
		Description: "Fluid detection results in score penalty",
		Enabled:     true,
		Severity:    "low",
		Action:      RuleActionPunishment,
		Condition: RuleCondition{
			Type:  ConditionFluidDetected,
			Count: 1,
		},
		CooldownMs:  1000,
		MaxTriggers: -1,
	})

	// Edge count rule
	rules = append(rules, GameRule{
		ID:          "rule_edge_target",
		Name:        "Edge Target",
		Description: "Reach the target number of edges",
		Enabled:     true,
		Severity:    "low",
		Action:      RuleActionLog,
		Condition: RuleCondition{
			Type:     ConditionEdgeCount,
			Operator: ">=",
			Value:    float64(config.TargetEdges),
		},
		CooldownMs:  0,
		MaxTriggers: 1,
	})

	// Time running out rule
	if !config.UseInfiniteDuration {
		rules = append(rules, GameRule{
			ID:          "rule_time_warning",
			Name:        "Time Warning",
			Description: "Warn when time is running out",
			Enabled:     true,
			Severity:    "low",
			Action:      RuleActionWarning,
			Condition: RuleCondition{
				Type:     ConditionTimeElapsed,
				Operator: ">=",
				Value:    float64(config.DurationMs) * 0.9, // 90% of time
			},
			CooldownMs:  60000, // 1 minute
			MaxTriggers: 3,
		})
	}

	return rules
}

// CheckRule checks if a rule is triggered
func (d *GameDirector) CheckRule(sessionID string, conditionType ConditionType, value float64) []GameRule {
	d.mu.RLock()
	defer d.mu.RUnlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return nil
	}

	triggeredRules := make([]GameRule, 0)

	for i := range session.Rules {
		rule := &session.Rules[i]

		if !rule.Enabled {
			continue
		}

		// Check cooldown
		if rule.CooldownMs > 0 {
			// Simplified cooldown check
			continue
		}

		// Check max triggers
		if rule.MaxTriggers > 0 && rule.TriggerCount >= rule.MaxTriggers {
			continue
		}

		// Check condition
		if rule.Condition.Type == conditionType {
			if d.checkCondition(rule.Condition, value, session) {
				triggeredRules = append(triggeredRules, *rule)
			}
		}
	}

	return triggeredRules
}

// checkCondition checks if a condition is met
func (d *GameDirector) checkCondition(condition RuleCondition, value float64, session *GameSession) bool {
	// Get the actual value based on condition type
	var actualValue float64

	switch condition.Type {
	case ConditionMotionViolation:
		actualValue = float64(session.Progress.Violations)
	case ConditionFluidDetected:
		actualValue = float64(session.Progress.FluidDetections)
	case ConditionOrgasmDetected:
		actualValue = float64(session.Progress.OrgasmCount)
	case ConditionEdgeCount:
		actualValue = float64(session.Progress.EdgesAchieved)
	case ConditionTimeElapsed:
		actualValue = float64(session.Progress.TimeElapsedMs)
	case ConditionScoreReached:
		actualValue = session.Progress.Score
	default:
		actualValue = value
	}

	// Apply operator
	switch condition.Operator {
	case ">":
		return actualValue > condition.Value
	case ">=":
		return actualValue >= condition.Value
	case "<":
		return actualValue < condition.Value
	case "<=":
		return actualValue <= condition.Value
	case "==":
		return actualValue == condition.Value
	case "!=":
		return actualValue != condition.Value
	default:
		return actualValue >= condition.Value
	}
}

// TriggerRule triggers a rule and applies its action
func (d *GameDirector) TriggerRule(sessionID string, ruleID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	session, ok := d.activeSessions[sessionID]
	if !ok {
		return fmt.Errorf("game session not found: %s", sessionID)
	}

	// Find rule
	var rule *GameRule
	for i := range session.Rules {
		if session.Rules[i].ID == ruleID {
			rule = &session.Rules[i]
			break
		}
	}

	if rule == nil {
		return fmt.Errorf("rule not found: %s", ruleID)
	}

	if !rule.Enabled {
		return fmt.Errorf("rule disabled: %s", ruleID)
	}

	// Check max triggers
	if rule.MaxTriggers > 0 && rule.TriggerCount >= rule.MaxTriggers {
		return fmt.Errorf("rule max triggers reached: %s", ruleID)
	}

	// Increment trigger count
	rule.TriggerCount++

	// Apply action
	return d.applyRuleAction(session, rule)
}

// applyRuleAction applies a rule action
func (d *GameDirector) applyRuleAction(session *GameSession, rule *GameRule) error {
	// Emit rule triggered event
	d.emitRuleTriggered(*session, *rule)

	switch rule.Action {
	case RuleActionWarning:
		// Just log a warning
		d.LogWarning(fmt.Sprintf("Rule warning: %s", rule.Name))
		d.emitWarning(*session, rule.Name)

	case RuleActionPunishment:
		// Apply punishment
		d.emitPunishment(*session, rule.Name, rule.Severity)

	case RuleActionEndGame:
		// End the game
		outcome := OutcomeDefeat
		if rule.Severity == "low" {
			outcome = OutcomeDefeat
		}
		go func() {
			d.EndGame(session.ID, outcome)
		}()

	case RuleActionResetProgress:
		// Reset progress
		d.resetProgress(session)
		d.emitProgressUpdated(*session)

	case RuleActionIncreaseDifficulty:
		// THIS USED TO DO NOTHING AT ALL. It multiplied IntensityMultiplier
		// and SensitivityMultiplier, and nothing read either, so a rule whose
		// whole job was to make the game harder changed two numbers and went
		// home.
		//
		// The multiplier now softens consequences (see configScale in
		// cmd/server), where it can only reduce. So raising it toward 1 means
		// LESS softening, which is what increasing the difficulty should feel
		// like, and it stops mattering once it reaches 1 rather than running
		// away upward. SensitivityMultiplier is gone: it scaled nothing, and
		// no arousal input is wired for it to scale.
		session.Config.IntensityMultiplier *= 1.1
		d.emitDifficultyChanged(*session, "increased")

	case RuleActionAddTime:
		// Add time
		session.Progress.TimeRemainingMs += 60000 // 1 minute
		d.emitTimeUpdated(*session)

	case RuleActionRemoveTime:
		// Remove time
		session.Progress.TimeRemainingMs -= 30000 // 30 seconds
		if session.Progress.TimeRemainingMs < 0 {
			session.Progress.TimeRemainingMs = 0
		}
		d.emitTimeUpdated(*session)

	case RuleActionTriggerConsequence:
		// Trigger a consequence
		d.emitConsequenceTriggered(*session, rule.Name, rule.Severity)

	case RuleActionLog:
		// Just log
		d.LogInfo(fmt.Sprintf("Rule triggered: %s", rule.Name))

	case RuleActionIgnore:
		// Do nothing
		return nil
	}

	return nil
}

// =============================================================================
// Statistics Management
// =============================================================================

func (d *GameDirector) updateGameEndStats(session *GameSession) {
	d.stats.TotalGamesPlayed++

	switch session.Outcome {
	case OutcomeVictory:
		d.stats.TotalVictories++
		d.stats.TotalGamesCompleted++
		d.stats.AverageScore = (d.stats.AverageScore*float64(d.stats.TotalGamesCompleted-1) + session.Progress.Score) / float64(d.stats.TotalGamesCompleted)

		d.stats.TotalTimePlayedMs += session.DurationMs
		d.stats.TotalEdges += session.Progress.EdgesAchieved
		d.stats.TotalOrgasms += session.Progress.OrgasmCount
		d.stats.TotalViolations += session.Progress.Violations

		if session.Progress.CompletionPercent > 0 {
			d.stats.AverageCompletion = (d.stats.AverageCompletion*float64(d.stats.TotalGamesCompleted-1) + session.Progress.CompletionPercent) / float64(d.stats.TotalGamesCompleted)
		}

		if session.DurationMs > d.stats.LongestSessionMs {
			d.stats.LongestSessionMs = session.DurationMs
		}

		if session.Progress.LongestStreak > d.stats.LongestStreak {
			d.stats.LongestStreak = session.Progress.LongestStreak
		}

	case OutcomeDefeat:
		d.stats.TotalDefeats++
		d.stats.TotalTimePlayedMs += session.DurationMs

	case OutcomeTimeout:
		d.stats.TotalTimePlayedMs += session.DurationMs

	default:
		// Other outcomes
		d.stats.TotalTimePlayedMs += session.DurationMs
	}

	d.LogInfo(fmt.Sprintf("Game stats updated. Total: %d, Victories: %d, Defeats: %d",
		d.stats.TotalGamesPlayed, d.stats.TotalVictories, d.stats.TotalDefeats))
}

// GetStatistics returns game statistics
func (d *GameDirector) GetStatistics() GameStatistics {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return d.stats
}

// ResetStatistics resets the statistics
func (d *GameDirector) ResetStatistics() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.stats = GameStatistics{
		GamesByType:       make(map[string]int),
		GamesByMode:       make(map[string]int),
		GamesByDifficulty: make(map[string]int),
	}

	d.LogInfo("Game statistics reset")
}

// =============================================================================
// Helper Functions
// =============================================================================

func (d *GameDirector) validateConfig(config GameConfig) error {
	// Validate game type
	validTypes := []GameType{TypeFreePlay, TypeEdgeTraining, TypeDenial, TypeOrgasmControl, TypePatternPlay, TypeEndurance, TypeIntensity, TypeRuination, TypeMultipleOrgasm, TypeCustom}
	valid := false
	for _, t := range validTypes {
		if t == config.GameType {
			valid = true
			break
		}
	}
	if !valid && config.GameType != "" {
		return fmt.Errorf("invalid game type: %s", config.GameType)
	}

	// An unrecognised orgasm penalty is refused rather than defaulted: a
	// typo that silently means "no consequence" is exactly the failure this
	// field already had.
	switch orgasmPenaltyOf(config) {
	case PenaltyNone, PenaltyScore, PenaltyResetProgress, PenaltyEndGame:
	default:
		return fmt.Errorf("invalid orgasm penalty: %s", config.OrgasmPenalty)
	}

	// Validate game mode
	validModes := []GameMode{ModeSinglePlayer, ModeCooperative, ModeCompetitive, ModeChallenge, ModeTraining, ModeEndurance, ModeSpeedrun, ModeCustom}
	valid = false
	for _, m := range validModes {
		if m == config.GameMode {
			valid = true
			break
		}
	}
	if !valid && config.GameMode != "" {
		return fmt.Errorf("invalid game mode: %s", config.GameMode)
	}

	// Validate difficulty
	validDifficulties := []GameDifficulty{DifficultyBeginner, DifficultyEasy, DifficultyNormal, DifficultyHard, DifficultyExpert, DifficultyCustom}
	valid = false
	for _, diff := range validDifficulties {
		if diff == config.GameDifficulty {
			valid = true
			break
		}
	}
	if !valid && config.GameDifficulty != "" {
		return fmt.Errorf("invalid game difficulty: %s", config.GameDifficulty)
	}

	return nil
}

func (d *GameDirector) getTotalLevels(config GameConfig) int {
	// Calculate based on targets
	total := 1

	if config.TargetEdges > 0 {
		total = config.TargetEdges / 5
		if total < 1 {
			total = 1
		}
	}

	return total
}

func (d *GameDirector) createScoringSystem(config GameConfig) ScoringSystem {
	if config.ScoringSystem != (ScoringSystem{}) {
		return config.ScoringSystem
	}

	scoring := DefaultScoringSystem()

	// Adjust based on difficulty
	switch config.GameDifficulty {
	case DifficultyBeginner:
		scoring.PointsPerEdge = 50
		scoring.PointsPerPattern = 25
		scoring.PenaltyPerViolation = -10
		scoring.PenaltyPerOrgasm = -50

	case DifficultyEasy:
		scoring.PointsPerEdge = 75
		scoring.PointsPerPattern = 35
		scoring.PenaltyPerViolation = -25
		scoring.PenaltyPerOrgasm = -100

	case DifficultyHard:
		scoring.PointsPerEdge = 150
		scoring.PointsPerPattern = 75
		scoring.PenaltyPerViolation = -50
		scoring.PenaltyPerOrgasm = -200

	case DifficultyExpert:
		scoring.PointsPerEdge = 200
		scoring.PointsPerPattern = 100
		scoring.PenaltyPerViolation = -100
		scoring.PenaltyPerOrgasm = -500
	}

	return scoring
}

func (d *GameDirector) resetProgress(session *GameSession) {
	session.Progress = GameProgress{
		CurrentLevel:      1,
		TotalLevels:       session.Progress.TotalLevels,
		CurrentStage:      1,
		TotalStages:       session.Progress.TotalStages,
		CompletionPercent: 0,
		EdgesAchieved:     0,
		EdgesTarget:       session.Config.TargetEdges,
		TimeElapsedMs:     0,
		TimeRemainingMs:   session.Config.DurationMs,
		Score:             0,
		CurrentStreak:     0,
		LongestStreak:     0,
		Violations:        0,
		FluidDetections:   0,
		OrgasmCount:       0,
		PatternsCompleted: 0,
	}
}

func (d *GameDirector) generateSessionID() string {
	d.sessionCounter++
	return fmt.Sprintf("game_%s_%d", d.GetID(), d.sessionCounter)
}

func (d *GameDirector) generateGameID() string {
	d.gameCounter++
	return fmt.Sprintf("game_%d", d.gameCounter)
}

// =============================================================================
// Event Emission
// =============================================================================

func (d *GameDirector) emitGameCreated(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageGameCreated, d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameStarted(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageGameStarted, d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGamePaused(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageGamePaused, d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameResumed(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageGameResumed, d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameEnded(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage(core.MessageGameEnded, d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameVictory(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("game_victory", d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameDefeat(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("game_defeat", d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGameRestarted(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("game_restarted", d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitGamePhaseChanged(session GameSession, newPhase GamePhase) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"session":  session,
		"newPhase": newPhase,
	}

	msg := core.NewAgentMessage("game_phase_changed", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitProgressUpdated(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("game_progress_updated", d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitRuleTriggered(session GameSession, rule GameRule) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"session": session,
		"rule":    rule,
	}

	msg := core.NewAgentMessage("game_rule_triggered", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitWarning(session GameSession, message string) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"session": session,
		"message": message,
	}

	msg := core.NewAgentMessage("game_warning", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitPunishment(session GameSession, ruleName string, severity string) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"session":  session,
		"rule":     ruleName,
		"severity": severity,
	}

	msg := core.NewAgentMessage("game_punishment", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitConsequenceTriggered(session GameSession, ruleName string, severity string) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"sessionId": session.ID,
		"ruleName":  ruleName,
		"severity":  severity,
	}

	msg := core.NewAgentMessage("consequence_trigger", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitDifficultyChanged(session GameSession, change string) {
	if d.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"session": session,
		"change":  change,
	}

	msg := core.NewAgentMessage("game_difficulty_changed", d.GetID()).
		WithPayload(payload)

	d.GetMessageBus().Broadcast(msg)
}

func (d *GameDirector) emitTimeUpdated(session GameSession) {
	if d.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("game_time_updated", d.GetID()).
		WithPayload(session)

	d.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Message Handlers
// =============================================================================

func (d *GameDirector) setupMessageHandlers() {
	// Handle game creation
	d.OnMessage(core.MessageCreateGame, func(msg *core.AgentMessage) {
		var config GameConfig

		if err := msg.GetPayload(&config); err != nil {
			d.LogError(fmt.Sprintf("Failed to parse create game: %v", err))
			return
		}

		session, err := d.CreateGame(config)
		if err != nil {
			d.LogError(fmt.Sprintf("Failed to create game: %v", err))
			return
		}

		// Auto-start if configured
		if config.AutoStart {
			if err := d.StartGame(session.ID); err != nil {
				d.LogError(fmt.Sprintf("Failed to start game: %v", err))
			}
		}
	})

	// Handle game start
	d.OnMessage(core.MessageStartGame, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string `json:"sessionId"`
			GameID    string `json:"gameId"`
		}

		if err := msg.GetPayload(&data); err != nil {
			d.LogError(fmt.Sprintf("Failed to parse start game: %v", err))
			return
		}

		sessionID := data.SessionID
		if sessionID == "" {
			sessionID = data.GameID
		}

		if err := d.StartGame(sessionID); err != nil {
			d.LogError(fmt.Sprintf("Failed to start game: %v", err))
			return
		}
	})

	// Handle game pause
	d.OnMessage(core.MessageGamePaused, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string `json:"sessionId"`
			Manual    bool   `json:"manual"`
		}

		if err := msg.GetPayload(&data); err == nil {
			d.PauseGame(data.SessionID, data.Manual)
		}
	})

	// Handle game resume
	d.OnMessage(core.MessageGameResumed, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string `json:"sessionId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			d.ResumeGame(data.SessionID)
		}
	})

	// Handle game end
	d.OnMessage(core.MessageEndGame, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string      `json:"sessionId"`
			Outcome   GameOutcome `json:"outcome"`
		}

		if err := msg.GetPayload(&data); err == nil {
			if data.Outcome == "" {
				data.Outcome = OutcomeInterrupted
			}
			d.EndGame(data.SessionID, data.Outcome)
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
			// If session ID not specified, use current session
			if data.SessionID == "" {
				if d.currentSession != nil {
					data.SessionID = d.currentSession.ID
				}
			}

			if data.SessionID != "" {
				d.AddEdge(data.SessionID)
			}
		}
	})

	// Handle orgasm detected
	d.OnMessage(core.MessageOrgasmDetected, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string  `json:"sessionId"`
			VolumeMl  float64 `json:"volumeMl"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// If session ID not specified, use current session
			if data.SessionID == "" {
				if d.currentSession != nil {
					data.SessionID = d.currentSession.ID
				}
			}

			if data.SessionID != "" {
				d.AddOrgasm(data.SessionID, data.VolumeMl)

				// Check rules
				rules := d.CheckRule(data.SessionID, ConditionOrgasmDetected, 1)
				for _, rule := range rules {
					d.TriggerRule(data.SessionID, rule.ID)
				}
			}
		}
	})

	// Handle motion violation
	d.OnMessage(core.MessageMotionViolation, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string `json:"sessionId"`
			Severity  string `json:"severity"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// If session ID not specified, use current session
			if data.SessionID == "" {
				if d.currentSession != nil {
					data.SessionID = d.currentSession.ID
				}
			}

			if data.SessionID != "" {
				d.AddViolation(data.SessionID)

				// Check rules
				rules := d.CheckRule(data.SessionID, ConditionMotionViolation, 1)
				for _, rule := range rules {
					d.TriggerRule(data.SessionID, rule.ID)
				}
			}
		}
	})

	// Handle fluid detected
	d.OnMessage(core.MessageFluidDetected, func(msg *core.AgentMessage) {
		var data struct {
			SessionID string  `json:"sessionId"`
			VolumeMl  float64 `json:"volumeMl"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// If session ID not specified, use current session
			if data.SessionID == "" {
				if d.currentSession != nil {
					data.SessionID = d.currentSession.ID
				}
			}

			if data.SessionID != "" {
				d.AddFluidDetection(data.SessionID, data.VolumeMl)

				// Check rules
				rules := d.CheckRule(data.SessionID, ConditionFluidDetected, data.VolumeMl)
				for _, rule := range rules {
					d.TriggerRule(data.SessionID, rule.ID)
				}
			}
		}
	})

	// Handle pattern complete
	d.OnMessage("pattern_completed", func(msg *core.AgentMessage) {
		var data struct {
			SessionID string `json:"sessionId"`
			PatternID string `json:"patternId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			// If session ID not specified, use current session
			if data.SessionID == "" {
				if d.currentSession != nil {
					data.SessionID = d.currentSession.ID
				}
			}

			if data.SessionID != "" {
				d.AddPatternComplete(data.SessionID)

				// Check rules
				rules := d.CheckRule(data.SessionID, ConditionPatternComplete, 1)
				for _, rule := range rules {
					d.TriggerRule(data.SessionID, rule.ID)
				}
			}
		}
	})

	// Handle ping
	d.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, d.GetID())
		d.SendMessage(pong)
	})
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (d *GameDirector) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageCreateGame,
			core.MessageStartGame,
			core.MessageGameStarted,
			core.MessageGamePaused,
			core.MessageGameResumed,
			core.MessageEndGame,
			core.MessageGameEnded,
			core.MessageEdgeDetected,
			core.MessageMotionViolation,
			core.MessageOrgasmDetected,
			core.MessageFluidDetected,
			core.MessagePing,
			core.MessagePong,
			"game_created",
			"game_victory",
			"game_defeat",
			"game_restarted",
			"game_phase_changed",
			"game_progress_updated",
			"game_rule_triggered",
			"game_warning",
			"game_punishment",
			"consequence_trigger",
			"game_difficulty_changed",
			"game_time_updated",
			"pattern_completed",
		},
		ProvidedServices: []string{
			"game_management",
			"game_session_control",
			"game_rules",
			"game_scoring",
			"game_progress_tracking",
			"game_statistics",
			"game_library",
		},
		RequiredServices: []string{},
		Dependencies:     []string{},
		IsSingleton:      true,
	}
}

// =============================================================================
// Utility Functions
// =============================================================================

// toLower lowercases a string.
//
// It used to be `return "" // Simplified`, a stub that returned the empty
// string for every input. Its only caller is GetGameConfigPreset, which
// lowercases the requested name before matching it, so every preset name
// became "", matched no case, and fell to the default — EVERY preset in the
// agent system returned DefaultGameConfig(), edge training with orgasms
// forbidden. Six games were listed and all six started the same one.
//
// Nothing tested it, and the one preset that appeared to work did so only
// because the broken default happened to be edge training.
func toLower(s string) string {
	return strings.ToLower(s)
}

// Prevent unused import warnings
var _ = log.Println
var _ = json.Marshal
var _ = rand.Seed

func init() {
	rand.Seed(time.Now().UnixNano())
}
