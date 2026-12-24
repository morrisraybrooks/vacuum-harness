// Package core provides the base agent implementation
package core

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// Agent is the interface that all agents must implement
type Agent interface {
	// Lifecycle
	Initialize(config AgentConfig) error
	Start() error
	Stop() error
	Pause() error
	Resume() error

	// State
	GetID() string
	GetName() string
	GetDescription() string
	GetState() AgentState
	GetPriority() AgentPriority
	GetCapabilities() AgentCapabilities

	// Message handling
	GetMessageBus() *MessageBus
	SetMessageBus(bus *MessageBus)
	HandleMessage(msg *AgentMessage)
	SendMessage(msg *AgentMessage) error

	// Configuration
	GetConfig() AgentConfig
	SetConfig(config AgentConfig)
}

// AgentHandler is a function that handles messages for an agent
type AgentHandler func(*AgentMessage)

// =============================================================================
// Base Agent Implementation
// =============================================================================

// BaseAgent provides the common functionality for all agents
type BaseAgent struct {
	mu sync.RWMutex

	// Identity
	id          string
	name        string
	description string

	// State
	state     AgentState
	priority  AgentPriority
	enabled   bool
	autoStart bool

	// Configuration
	config AgentConfig

	// Dependencies
	messageBus *MessageBus

	// Message handling
	messageHandlers map[MessageType]AgentHandler
	defaultHandler  AgentHandler

	// Context
	context context.Context
	cancel  context.CancelFunc

	// Lifecycle
	startedAt       time.Time
	stoppedAt       time.Time
	initializeCount int
	startCount      int

	// Logging
	logger *log.Logger
}

// NewBaseAgent creates a new base agent
func NewBaseAgent(id, name, description string) *BaseAgent {
	return &BaseAgent{
		id:              id,
		name:            name,
		description:     description,
		state:           StateUninitialized,
		priority:        AgentPriorityMedium,
		enabled:         true,
		autoStart:       false,
		config:          DefaultAgentConfig(id, name, description),
		messageHandlers: make(map[MessageType]AgentHandler),
		logger:          log.Default(),
	}
}

// =============================================================================
// Lifecycle Methods
// =============================================================================

// Initialize initializes the agent
func (a *BaseAgent) Initialize(config AgentConfig) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state != StateUninitialized && a.state != StateStopped {
		return fmt.Errorf("agent %s is not in a state that can be initialized (current: %s)", a.id, a.state)
	}

	// Merge configuration
	if config.AgentID != "" {
		a.id = config.AgentID
	}
	if config.Name != "" {
		a.name = config.Name
	}
	if config.Description != "" {
		a.description = config.Description
	}
	a.config = config

	// Set priority
	if config.Priority != 0 {
		a.priority = config.Priority
	}

	a.enabled = config.Enabled
	a.autoStart = config.AutoStart

	// Update state
	a.state = StateInitialized
	a.initializeCount++

	a.LogInfo("Agent initialized")

	return nil
}

// Start starts the agent
func (a *BaseAgent) Start() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state == StateRunning || a.state == StateStarting {
		return fmt.Errorf("agent %s is already running", a.id)
	}

	if a.state != StateInitialized && a.state != StatePaused {
		return fmt.Errorf("agent %s must be initialized before starting (current: %s)", a.id, a.state)
	}

	// Create context
	a.context, a.cancel = context.WithCancel(context.Background())

	// Register with message bus if available
	if a.messageBus != nil {
		a.messageBus.RegisterAgent(a.id)
	}

	// Update state
	a.state = StateStarting
	a.startedAt = time.Now()

	// Subclass-specific start logic would go here
	// For base agent, we just transition to running
	a.state = StateRunning
	a.startCount++

	a.LogInfo("Agent started")

	return nil
}

// Stop stops the agent
func (a *BaseAgent) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state == StateStopped || a.state == StateStopping {
		return fmt.Errorf("agent %s is already stopped", a.id)
	}

	// Cancel context
	if a.cancel != nil {
		a.cancel()
	}

	// Unregister from message bus
	if a.messageBus != nil {
		a.messageBus.UnregisterAgent(a.id)
	}

	// Update state
	a.state = StateStopping
	a.stoppedAt = time.Now()

	// Subclass-specific stop logic would go here
	a.state = StateStopped

	a.LogInfo("Agent stopped")

	return nil
}

// Pause pauses the agent
func (a *BaseAgent) Pause() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state != StateRunning {
		return fmt.Errorf("agent %s must be running to pause (current: %s)", a.id, a.state)
	}

	a.state = StatePaused
	a.LogInfo("Agent paused")

	return nil
}

// Resume resumes the agent
func (a *BaseAgent) Resume() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state != StatePaused {
		return fmt.Errorf("agent %s must be paused to resume (current: %s)", a.id, a.state)
	}

	a.state = StateRunning
	a.LogInfo("Agent resumed")

	return nil
}

// =============================================================================
// State Accessors
// =============================================================================

// GetID returns the agent ID
func (a *BaseAgent) GetID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.id
}

// GetName returns the agent name
func (a *BaseAgent) GetName() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.name
}

// GetDescription returns the agent description
func (a *BaseAgent) GetDescription() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.description
}

// GetState returns the current state
func (a *BaseAgent) GetState() AgentState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state
}

// GetPriority returns the agent priority
func (a *BaseAgent) GetPriority() AgentPriority {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.priority
}

// GetCapabilities returns the agent capabilities
func (a *BaseAgent) GetCapabilities() AgentCapabilities {
	return AgentCapabilities{
		SupportedMessageTypes: []MessageType{},
		ProvidedServices:      []string{},
		RequiredServices:      []string{},
		Dependencies:          []string{},
		IsSingleton:           true,
	}
}

// =============================================================================
// Message Handling
// =============================================================================

// GetMessageBus returns the message bus
func (a *BaseAgent) GetMessageBus() *MessageBus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.messageBus
}

// SetMessageBus sets the message bus
func (a *BaseAgent) SetMessageBus(bus *MessageBus) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Unregister from old bus
	if a.messageBus != nil {
		a.messageBus.UnregisterAgent(a.id)
	}

	a.messageBus = bus

	// Register with the new bus, and carry over every type this agent
	// already has a handler for - handlers are usually installed during
	// Initialize, before the bus is attached.
	if bus != nil {
		bus.RegisterAgentHandler(a.id, a.HandleMessage)
		for msgType := range a.messageHandlers {
			bus.Subscribe(a.id, msgType)
		}
	}
}

// HandleMessage handles an incoming message
func (a *BaseAgent) HandleMessage(msg *AgentMessage) {
	// Take the handler under the lock, then release it before running the
	// handler. Handlers reach back into their own agent - the dialogue
	// agent's call Speak, which takes the write lock - so holding a read
	// lock across the call would deadlock on the first message delivered.
	a.mu.RLock()
	id := a.id
	handler, ok := a.messageHandlers[msg.Type]
	fallback := a.defaultHandler
	a.mu.RUnlock()

	// Check if this message is for us
	if msg.Receiver != "" && msg.Receiver != id {
		return
	}

	// Log the message
	a.LogDebug(fmt.Sprintf("Received message: %s from %s", msg.Type, msg.Sender))

	// Try to find a specific handler
	if ok {
		handler(msg)
		return
	}

	// Use default handler
	if fallback != nil {
		fallback(msg)
	}
}

// SendMessage sends a message through the message bus
func (a *BaseAgent) SendMessage(msg *AgentMessage) error {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.messageBus == nil {
		return fmt.Errorf("no message bus configured")
	}

	// Set sender if not already set
	if msg.Sender == "" {
		msg.Sender = a.id
	}

	return a.messageBus.Send(msg)
}

// OnMessage registers a handler for a specific message type
func (a *BaseAgent) OnMessage(msgType MessageType, handler AgentHandler) {
	a.mu.Lock()
	a.messageHandlers[msgType] = handler
	bus := a.messageBus
	id := a.id
	a.mu.Unlock()

	// Registering a handler is also a statement of interest: without the
	// subscription the bus has no reason to route this type here, and the
	// handler would never run.
	if bus != nil {
		bus.RegisterAgentHandler(id, a.HandleMessage)
		bus.Subscribe(id, msgType)
	}
}

// OnDefault sets the default message handler
func (a *BaseAgent) OnDefault(handler AgentHandler) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.defaultHandler = handler
}

// SendToAgent sends a message to a specific agent
func (a *BaseAgent) SendToAgent(receiver string, msgType MessageType, payload interface{}) error {
	msg := NewAgentMessage(msgType, a.id).
		WithReceiver(receiver).
		WithPayload(payload)
	return a.SendMessage(msg)
}

// SendToType sends a message to all agents that handle this message type
func (a *BaseAgent) SendToType(msgType MessageType, payload interface{}) error {
	msg := NewAgentMessage(msgType, a.id).
		WithPayload(payload)
	return a.SendMessage(msg)
}

// Broadcast sends a message to all agents
func (a *BaseAgent) Broadcast(msgType MessageType, payload interface{}) error {
	msg := NewAgentMessage(msgType, a.id).
		WithPayload(payload)
	return a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Configuration
// =============================================================================

// GetConfig returns the current configuration
func (a *BaseAgent) GetConfig() AgentConfig {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config
}

// SetConfig sets the configuration
func (a *BaseAgent) SetConfig(config AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if config.AgentID != "" {
		a.id = config.AgentID
	}
	if config.Name != "" {
		a.name = config.Name
	}
	if config.Description != "" {
		a.description = config.Description
	}

	if config.Priority != 0 {
		a.priority = config.Priority
	}

	a.enabled = config.Enabled
	a.autoStart = config.AutoStart
	a.config = config

	a.LogInfo("Configuration updated")
}

// =============================================================================
// Utility Methods
// =============================================================================

// IsRunning returns true if the agent is running
func (a *BaseAgent) IsRunning() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.state == StateRunning
}

// IsEnabled returns true if the agent is enabled
func (a *BaseAgent) IsEnabled() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.enabled
}

// Uptime returns how long the agent has been running
func (a *BaseAgent) Uptime() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.startedAt.IsZero() {
		return 0
	}

	if a.stoppedAt.After(a.startedAt) {
		return a.stoppedAt.Sub(a.startedAt)
	}

	return time.Since(a.startedAt)
}

// =============================================================================
// Logging
// =============================================================================

// LogDebug logs a debug message
func (a *BaseAgent) LogDebug(msg string) {
	a.logger.Printf("[DEBUG] %s: %s", a.id, msg)
}

// LogInfo logs an info message
func (a *BaseAgent) LogInfo(msg string) {
	a.logger.Printf("[INFO] %s: %s", a.id, msg)
}

// LogWarning logs a warning message
func (a *BaseAgent) LogWarning(msg string) {
	a.logger.Printf("[WARN] %s: %s", a.id, msg)
}

// LogError logs an error message
func (a *BaseAgent) LogError(msg string) {
	a.logger.Printf("[ERROR] %s: %s", a.id, msg)
}

// SetLogger sets a custom logger
func (a *BaseAgent) SetLogger(logger *log.Logger) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logger = logger
}
