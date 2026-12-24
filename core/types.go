// Package core provides the foundation types for the agent harness
package core

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"
)

// =============================================================================
// Message Types
// =============================================================================

// MessageType represents the type of message passed between agents
type MessageType string

const (
	// Game events
	MessageGameCreated    MessageType = "game_created"
	MessageCreateGame     MessageType = "create_game"
	MessageGameStarted    MessageType = "game_started"
	MessageStartGame      MessageType = "start_game"
	MessageGameEnded      MessageType = "game_ended"
	MessageEndGame        MessageType = "end_game"
	MessageGamePaused     MessageType = "game_paused"
	MessageGameResumed    MessageType = "game_resumed"
	MessageEdgeDetected   MessageType = "edge_detected"
	MessageOrgasmDetected MessageType = "orgasm_detected"

	// Agent events
	MessageConsequenceRequest MessageType = "consequence_request"
	MessageRewardRequest      MessageType = "reward_request"
	MessagePunishmentRequest  MessageType = "punishment_request"
	MessageDialogueSpeak      MessageType = "dialogue_speak"
	MessageUserSpeech         MessageType = "user_speech"

	// Motion events
	MessageMotionData      MessageType = "motion_data"
	MessageMotionViolation MessageType = "motion_violation"

	// Fluid events
	MessageFluidData           MessageType = "fluid_data"
	MessageFluidDetected       MessageType = "fluid_detected"
	MessageEjaculationDetected MessageType = "ejaculation_detected"
	MessageLeakageDetected     MessageType = "leakage_detected"

	// System events
	MessageSystemWarning  MessageType = "system_warning"
	MessageSystemError    MessageType = "system_error"
	MessageSystemCritical MessageType = "system_critical"
	MessageEmergencyStop  MessageType = "emergency_stop"
	MessageSafetyVeto     MessageType = "safety_veto"

	// Calibration events
	MessageCalibrationStart    MessageType = "calibration_start"
	MessageCalibrationComplete MessageType = "calibration_complete"

	// Monitoring events
	MessageAgentHeartbeat MessageType = "agent_heartbeat"
	MessageAgentError     MessageType = "agent_error"

	// Generic
	MessagePing MessageType = "ping"
	MessagePong MessageType = "pong"
)

// MessagePriority represents the priority of a message
type MessagePriority int

const (
	PriorityCritical MessagePriority = iota
	PriorityHigh
	PriorityNormal
	PriorityLow
)

// String returns the string representation of the priority
func (p MessagePriority) String() string {
	switch p {
	case PriorityCritical:
		return "CRITICAL"
	case PriorityHigh:
		return "HIGH"
	case PriorityNormal:
		return "NORMAL"
	case PriorityLow:
		return "LOW"
	default:
		return "UNKNOWN"
	}
}

// =============================================================================
// Agent Message
// =============================================================================

// AgentMessage represents a message passed between agents
type AgentMessage struct {
	ID        string                 `json:"id"`
	Type      MessageType            `json:"type"`
	Sender    string                 `json:"sender"`
	Receiver  string                 `json:"receiver,omitempty"` // Empty = broadcast
	Priority  MessagePriority        `json:"priority"`
	Timestamp time.Time              `json:"timestamp"`
	Payload   json.RawMessage        `json:"payload,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// NewAgentMessage creates a new agent message
func NewAgentMessage(msgType MessageType, sender string) *AgentMessage {
	return &AgentMessage{
		ID:        fmt.Sprintf("%s-%d", msgType, time.Now().UnixNano()),
		Type:      msgType,
		Sender:    sender,
		Priority:  PriorityNormal,
		Timestamp: time.Now(),
		Metadata:  make(map[string]interface{}),
	}
}

// WithReceiver sets the receiver for the message
func (m *AgentMessage) WithReceiver(receiver string) *AgentMessage {
	m.Receiver = receiver
	return m
}

// WithPriority sets the priority for the message
func (m *AgentMessage) WithPriority(priority MessagePriority) *AgentMessage {
	m.Priority = priority
	return m
}

// WithPayload sets the payload for the message
func (m *AgentMessage) WithPayload(payload interface{}) *AgentMessage {
	if payload != nil {
		var err error
		m.Payload, err = json.Marshal(payload)
		if err != nil {
			m.Payload = []byte(fmt.Sprintf(`{"error":"%s"}`, err.Error()))
		}
	}
	return m
}

// WithMetadata sets metadata for the message
func (m *AgentMessage) WithMetadata(key string, value interface{}) *AgentMessage {
	if m.Metadata == nil {
		m.Metadata = make(map[string]interface{})
	}
	m.Metadata[key] = value
	return m
}

// GetPayload decodes the payload into the provided interface
func (m *AgentMessage) GetPayload(v interface{}) error {
	if len(m.Payload) == 0 {
		return fmt.Errorf("no payload")
	}
	return json.Unmarshal(m.Payload, v)
}

// =============================================================================
// Agent States
// =============================================================================

// AgentState represents the current state of an agent
type AgentState int

const (
	StateUninitialized AgentState = iota
	StateInitialized
	StateStarting
	StateRunning
	StatePaused
	StateStopping
	StateStopped
	StateError
)

// String returns the string representation of the state
func (s AgentState) String() string {
	switch s {
	case StateUninitialized:
		return "UNINITIALIZED"
	case StateInitialized:
		return "INITIALIZED"
	case StateStarting:
		return "STARTING"
	case StateRunning:
		return "RUNNING"
	case StatePaused:
		return "PAUSED"
	case StateStopping:
		return "STOPPING"
	case StateStopped:
		return "STOPPED"
	case StateError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// =============================================================================
// Agent Priority
// =============================================================================

// AgentPriority represents the priority of an agent in the system
type AgentPriority int

const (
	AgentPriorityCritical AgentPriority = iota
	AgentPriorityHighest
	AgentPriorityHigh
	AgentPriorityMedium
	AgentPriorityLow
)

// String returns the string representation of the priority
func (p AgentPriority) String() string {
	switch p {
	case AgentPriorityCritical:
		return "CRITICAL"
	case AgentPriorityHigh:
		return "HIGH"
	case AgentPriorityMedium:
		return "MEDIUM"
	case AgentPriorityLow:
		return "LOW"
	default:
		return "UNKNOWN"
	}
}

// =============================================================================
// Agent Configuration
// =============================================================================

// AgentConfig represents the configuration for an agent
type AgentConfig struct {
	AgentID           string                 `json:"agentId"`
	Name              string                 `json:"name"`
	Description       string                 `json:"description"`
	Priority          AgentPriority          `json:"priority"`
	Enabled           bool                   `json:"enabled"`
	AutoStart         bool                   `json:"autoStart"`
	UpdateIntervalMs  int                    `json:"updateIntervalMs"`
	MessageBufferSize int                    `json:"messageBufferSize"`
	MaxRetries        int                    `json:"maxRetries"`
	TimeoutMs         int                    `json:"timeoutMs"`
	Metadata          map[string]interface{} `json:"metadata,omitempty"`
	GameID            string                 `json:"gameId"`
	SessionID         string                 `json:"sessionId"`
}

// DefaultAgentConfig returns a default agent configuration
func DefaultAgentConfig(agentID, name, description string) AgentConfig {
	return AgentConfig{
		AgentID:           agentID,
		Name:              name,
		Description:       description,
		Priority:          AgentPriorityMedium,
		Enabled:           true,
		AutoStart:         false,
		UpdateIntervalMs:  100,
		MessageBufferSize: 100,
		MaxRetries:        3,
		TimeoutMs:         5000,
		Metadata:          make(map[string]interface{}),
	}
}

// =============================================================================
// Agent Capabilities
// =============================================================================

// AgentCapabilities represents what an agent can do
type AgentCapabilities struct {
	SupportedMessageTypes []MessageType `json:"supportedMessageTypes"`
	ProvidedServices      []string      `json:"providedServices"`
	RequiredServices      []string      `json:"requiredServices"`
	Dependencies          []string      `json:"dependencies"`
	IsSingleton           bool          `json:"isSingleton"`
}

// =============================================================================
// Game Types
// =============================================================================

// GameType represents the type of game
type GameType string

const (
	GameTypeEdgeTraining    GameType = "edge_training"
	GameTypeDenialChallenge GameType = "denial_challenge"
	GameTypeMotionControl   GameType = "motion_control"
	GameTypePatternMatching GameType = "pattern_matching"
	GameTypeFreePlay        GameType = "free_play"
)

// GameState represents the current state of a game
type GameState string

const (
	GameStateUnknown   GameState = "unknown"
	GameStateWaiting   GameState = "waiting"
	GameStateRunning   GameState = "running"
	GameStatePaused    GameState = "paused"
	GameStateCompleted GameState = "completed"
	GameStateFailed    GameState = "failed"
	GameStateCancelled GameState = "cancelled"
	GameStatePostGame  GameState = "post_game"
)

// GameResult represents the result of a game
type GameResult string

const (
	GameResultNone      GameResult = "none"
	GameResultVictory   GameResult = "victory"
	GameResultFailure   GameResult = "failure"
	GameResultTimeout   GameResult = "timeout"
	GameResultCancelled GameResult = "cancelled"
)

// SubscriptionTier represents the user's subscription level
type SubscriptionTier string

const (
	TierFree    SubscriptionTier = "free"
	TierBasic   SubscriptionTier = "basic"
	TierPremium SubscriptionTier = "premium"
	TierElite   SubscriptionTier = "elite"
)

// =============================================================================
// Health and Safety Types
// =============================================================================

// SafetyLevel represents the safety level of an action
type SafetyLevel int

const (
	SafetyCritical SafetyLevel = iota
	SafetyHigh
	SafetyMedium
	SafetyLow
	SafetyNone
)

// String returns the string representation of the safety level
func (s SafetyLevel) String() string {
	switch s {
	case SafetyCritical:
		return "CRITICAL"
	case SafetyHigh:
		return "HIGH"
	case SafetyMedium:
		return "MEDIUM"
	case SafetyLow:
		return "LOW"
	case SafetyNone:
		return "NONE"
	default:
		return "UNKNOWN"
	}
}

// SafetyVeto represents a safety veto decision
type SafetyVeto struct {
	RequestID   string      `json:"requestId"`
	Action      string      `json:"action"`
	Vetoed      bool        `json:"vetoed"`
	Reason      string      `json:"reason"`
	SafetyLevel SafetyLevel `json:"safetyLevel"`
	Timestamp   time.Time   `json:"timestamp"`
	AgentID     string      `json:"agentId"`
}

// =============================================================================
// Counter and ID Generator
// =============================================================================

// counter is used for generating unique IDs
var counter uint64

// GenerateID generates a unique ID
func GenerateID(prefix string) string {
	id := atomic.AddUint64(&counter, 1)
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), id)
}

// GenerateMessageID generates a unique message ID
func GenerateMessageID() string {
	return GenerateID("msg")
}

// GenerateAgentID generates a unique agent ID
func GenerateAgentID(name string) string {
	return GenerateID(name)
}
