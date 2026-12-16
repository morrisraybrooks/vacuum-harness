// Package core provides the agent orchestrator
package core

import (
	"fmt"
	"log"
	"sort"
	"sync"
	"time"
)

// AgentFactory is a function that creates an agent
type AgentFactory func() Agent

// OrchestratorConfig holds configuration for the orchestrator
type OrchestratorConfig struct {
	StartOnInitialize bool          // Start all agents when orchestrator starts
	StartTimeout      time.Duration // Timeout for starting all agents
	StopTimeout       time.Duration // Timeout for stopping all agents
	DependencyCheck   bool          // Check agent dependencies before starting
	AutoRestart       bool          // Automatically restart failed agents
	MaxRestartAttempts int           // Maximum restart attempts per agent
}

// DefaultOrchestratorConfig returns a default configuration
func DefaultOrchestratorConfig() OrchestratorConfig {
	return OrchestratorConfig{
		StartOnInitialize: true,
		StartTimeout:      30 * time.Second,
		StopTimeout:       30 * time.Second,
		DependencyCheck:   true,
		AutoRestart:       true,
		MaxRestartAttempts: 3,
	}
}

// =============================================================================
// Agent Orchestrator
// =============================================================================

// Orchestrator manages the lifecycle of multiple agents
type Orchestrator struct {
	mu sync.RWMutex
	
	// Agents
	agents     map[string]Agent      // Agent ID to agent
	factories  map[string]AgentFactory // Agent ID to factory
	
	// Dependencies
	dependencies map[string][]string // Agent ID to list of dependency IDs
	
	// State
	messageBus *MessageBus
	knowledgeGraph interface{} // Placeholder for knowledge graph
	config     OrchestratorConfig
	started    bool
	startedAt  time.Time
	
	// Tracking
	startErrors map[string]error
	stopErrors  map[string]error
	
	// Context
	context  chan struct{}
	stopChan chan struct{}
}

// NewOrchestrator creates a new agent orchestrator
func NewOrchestrator(messageBus *MessageBus, config OrchestratorConfig) *Orchestrator {
	if config.StartTimeout <= 0 {
		config.StartTimeout = 30 * time.Second
	}
	if config.StopTimeout <= 0 {
		config.StopTimeout = 30 * time.Second
	}
	
	return &Orchestrator{
		agents:         make(map[string]Agent),
		factories:      make(map[string]AgentFactory),
		dependencies:   make(map[string][]string),
		messageBus:     messageBus,
		config:         config,
		startErrors:    make(map[string]error),
		stopErrors:     make(map[string]error),
		context:        make(chan struct{}),
		stopChan:       make(chan struct{}),
		startedAt:      time.Now(),
	}
}

// =============================================================================
// Agent Registration
// =============================================================================

// RegisterAgent registers an agent with the orchestrator
func (o *Orchestrator) RegisterAgent(agent Agent) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	if o.agents[agent.GetID()] != nil {
		return fmt.Errorf("agent %s already registered", agent.GetID())
	}
	
	// Set message bus if not already set
	if agent.GetMessageBus() == nil && o.messageBus != nil {
		agent.SetMessageBus(o.messageBus)
	}
	
	o.agents[agent.GetID()] = agent
	
	return nil
}

// RegisterFactory registers an agent factory
func (o *Orchestrator) RegisterFactory(id string, factory AgentFactory) {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	o.factories[id] = factory
}

// CreateAgent creates an agent from a registered factory
func (o *Orchestrator) CreateAgent(id string) (Agent, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	factory, ok := o.factories[id]
	if !ok {
		return nil, fmt.Errorf("factory for agent %s not found", id)
	}
	
	agent := factory()
	
	// Set message bus
	if o.messageBus != nil {
		agent.SetMessageBus(o.messageBus)
	}
	
	return agent, nil
}

// RegisterAgentWithFactory registers an agent using a factory
func (o *Orchestrator) RegisterAgentWithFactory(id string) error {
	agent, err := o.CreateAgent(id)
	if err != nil {
		return err
	}
	return o.RegisterAgent(agent)
}

// UnregisterAgent unregisters an agent
func (o *Orchestrator) UnregisterAgent(id string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	agent, ok := o.agents[id]
	if !ok {
		return fmt.Errorf("agent %s not found", id)
	}
	
	// Stop the agent if it's running
	if agent.GetState() == StateRunning || agent.GetState() == StateStarting {
		if err := agent.Stop(); err != nil {
			o.LogError(fmt.Sprintf("Error stopping agent %s: %v", id, err))
		}
	}
	
	delete(o.agents, id)
	
	return nil
}

// =============================================================================
// Dependencies
// =============================================================================

// AddDependency adds a dependency between agents
// dependent requires dependency to be started first
func (o *Orchestrator) AddDependency(dependent, dependency string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	o.dependencies[dependent] = append(o.dependencies[dependent], dependency)
}

// GetDependencies returns the dependencies for an agent
func (o *Orchestrator) GetDependencies(agentID string) []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	return o.dependencies[agentID]
}

// =============================================================================
// Lifecycle Management
// =============================================================================

// Initialize initializes all registered agents
func (o *Orchestrator) Initialize(configs map[string]AgentConfig) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	var errors []string
	
	// Sort agents by priority (higher priority first)
	priorities := make(map[AgentPriority][]Agent)
	for _, agent := range o.agents {
		priorities[agent.GetPriority()] = append(priorities[agent.GetPriority()], agent)
	}
	
	// Initialize in priority order (highest first)
	priorityOrder := []AgentPriority{
		AgentPriorityCritical,
		AgentPriorityHigh,
		AgentPriorityMedium,
		AgentPriorityLow,
	}
	
	for _, priority := range priorityOrder {
		for _, agent := range priorities[priority] {
			agentID := agent.GetID()
			
			// Get config for this agent
			var agentConfig AgentConfig
			if config, ok := configs[agentID]; ok {
				agentConfig = config
			} else {
				agentConfig = agent.GetConfig()
			}
			
			if err := agent.Initialize(agentConfig); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", agentID, err))
				o.startErrors[agentID] = err
				continue
			}
			
			// Auto-start if configured
			if agentConfig.AutoStart {
				if err := agent.Start(); err != nil {
					errors = append(errors, fmt.Sprintf("%s (auto-start): %v", agentID, err))
					o.startErrors[agentID] = err
				}
			}
		}
	}
	
	if len(errors) > 0 {
		return fmt.Errorf("initialization errors: %v", errors)
	}
	
	return nil
}

// StartAll starts all registered agents
func (o *Orchestrator) StartAll() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	if o.started {
		return fmt.Errorf("orchestrator already started")
	}
	
	// Sort agents by dependency order
	orderedAgents := o.getStartOrder()
	
	var errors []string
	for _, agent := range orderedAgents {
		if agent.GetState() != StateRunning && agent.GetState() != StateStarting {
			if err := agent.Start(); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", agent.GetID(), err))
				o.startErrors[agent.GetID()] = err
				
				// If dependency check is enabled, don't continue
				if o.config.DependencyCheck {
					break
				}
			}
		}
	}
	
	o.started = true
	
	if len(errors) > 0 {
		return fmt.Errorf("start errors: %v", errors)
	}
	
	return nil
}

// StopAll stops all registered agents in reverse dependency order
func (o *Orchestrator) StopAll() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	// Sort agents in reverse dependency order
	orderedAgents := o.getStopOrder()
	
	var errors []string
	for _, agent := range orderedAgents {
		if agent.GetState() == StateRunning || agent.GetState() == StateStarting {
			if err := agent.Stop(); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", agent.GetID(), err))
				o.stopErrors[agent.GetID()] = err
			}
		}
	}
	
	o.started = false
	
	if len(errors) > 0 {
		return fmt.Errorf("stop errors: %v", errors)
	}
	
	return nil
}

// PauseAll pauses all running agents
func (o *Orchestrator) PauseAll() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	var errors []string
	for _, agent := range o.agents {
		if agent.GetState() == StateRunning {
			if err := agent.Pause(); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", agent.GetID(), err))
			}
		}
	}
	
	if len(errors) > 0 {
		return fmt.Errorf("pause errors: %v", errors)
	}
	
	return nil
}

// ResumeAll resumes all paused agents
func (o *Orchestrator) ResumeAll() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	var errors []string
	for _, agent := range o.agents {
		if agent.GetState() == StatePaused {
			if err := agent.Resume(); err != nil {
				errors = append(errors, fmt.Sprintf("%s: %v", agent.GetID(), err))
			}
		}
	}
	
	if len(errors) > 0 {
		return fmt.Errorf("resume errors: %v", errors)
	}
	
	return nil
}

// RestartAll stops and then starts all agents
func (o *Orchestrator) RestartAll() error {
	if err := o.StopAll(); err != nil {
		return fmt.Errorf("stop error: %v", err)
	}
	
	// Small delay between stop and start
	time.Sleep(100 * time.Millisecond)
	
	if err := o.StartAll(); err != nil {
		return fmt.Errorf("start error: %v", err)
	}
	
	return nil
}

// =============================================================================
// Individual Agent Control
// =============================================================================

// StartAgent starts a specific agent
func (o *Orchestrator) StartAgent(id string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	agent, ok := o.agents[id]
	if !ok {
		return fmt.Errorf("agent %s not found", id)
	}
	
	// Check dependencies
	if o.config.DependencyCheck {
		deps := o.dependencies[id]
		for _, dep := range deps {
			depAgent, ok := o.agents[dep]
			if !ok {
				return fmt.Errorf("dependency %s for agent %s not found", dep, id)
			}
			if depAgent.GetState() != StateRunning {
				return fmt.Errorf("dependency %s for agent %s is not running", dep, id)
			}
		}
	}
	
	return agent.Start()
}

// StopAgent stops a specific agent
func (o *Orchestrator) StopAgent(id string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	agent, ok := o.agents[id]
	if !ok {
		return fmt.Errorf("agent %s not found", id)
	}
	
	// Check for dependents
	for dependent, deps := range o.dependencies {
		for _, dep := range deps {
			if dep == id {
				// This agent is a dependency of another
				depAgent, ok := o.agents[dependent]
				if ok && depAgent.GetState() == StateRunning {
					return fmt.Errorf("agent %s is required by %s which is running", id, dependent)
				}
			}
		}
	}
	
	return agent.Stop()
}

// =============================================================================
// Query Methods
// =============================================================================

// GetAgent returns an agent by ID
func (o *Orchestrator) GetAgent(id string) (Agent, bool) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	agent, ok := o.agents[id]
	return agent, ok
}

// GetAgents returns all registered agents
func (o *Orchestrator) GetAgents() map[string]Agent {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	agents := make(map[string]Agent)
	for id, agent := range o.agents {
		agents[id] = agent
	}
	return agents
}

// GetAgentIDs returns all agent IDs
func (o *Orchestrator) GetAgentIDs() []string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	ids := make([]string, 0, len(o.agents))
	for id := range o.agents {
		ids = append(ids, id)
	}
	return ids
}

// GetRunningAgents returns all running agents
func (o *Orchestrator) GetRunningAgents() []Agent {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	var running []Agent
	for _, agent := range o.agents {
		if agent.GetState() == StateRunning {
			running = append(running, agent)
		}
	}
	return running
}

// GetAgentsByPriority returns agents filtered by priority
func (o *Orchestrator) GetAgentsByPriority(priority AgentPriority) []Agent {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	var agents []Agent
	for _, agent := range o.agents {
		if agent.GetPriority() == priority {
			agents = append(agents, agent)
		}
	}
	return agents
}

// Count returns the number of registered agents
func (o *Orchestrator) Count() int {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return len(o.agents)
}

// IsRunning returns true if the orchestrator is running
func (o *Orchestrator) IsRunning() bool {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.started
}

// =============================================================================
// Status and Statistics
// =============================================================================

// AgentStatus holds the status of an agent
type AgentStatus struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	State        AgentState    `json:"state"`
	Priority     AgentPriority `json:"priority"`
	Uptime       string        `json:"uptime"`
	LastError    string        `json:"lastError,omitempty"`
	MessageQueue int           `json:"messageQueue"`
}

// OrchestratorStatus holds the status of the orchestrator
type OrchestratorStatus struct {
	Started          bool                   `json:"started"`
	TotalAgents      int                    `json:"totalAgents"`
	RunningAgents    int                    `json:"runningAgents"`
	PausedAgents     int                    `json:"pausedAgents"`
	StoppedAgents    int                    `json:"stoppedAgents"`
	StartErrors      int                    `json:"startErrors"`
	StopErrors       int                    `json:"stopErrors"`
	Uptime           string                 `json:"uptime"`
	Agents           []AgentStatus          `json:"agents"`
	StartTime        time.Time              `json:"startTime"`
}

// GetStatus returns the current status of the orchestrator
func (o *Orchestrator) GetStatus() OrchestratorStatus {
	o.mu.RLock()
	defer o.mu.RUnlock()
	
	var startTime time.Time
	status := OrchestratorStatus{
		Started:       o.started,
		TotalAgents:   len(o.agents),
		StartErrors:   len(o.startErrors),
		StopErrors:    len(o.stopErrors),
		Agents:        make([]AgentStatus, 0, len(o.agents)),
	}
	
	// Calculate uptime
	if o.started {
		startTime = o.startedAt
	}
	status.Uptime = time.Since(startTime).String()
	status.StartTime = startTime
	
	for id, agent := range o.agents {
		agentStatus := AgentStatus{
			ID:       id,
			Name:     agent.GetName(),
			State:    agent.GetState(),
			Priority: agent.GetPriority(),
			Uptime:   func() string { 
				if ba, ok := agent.(*BaseAgent); ok {
					return ba.Uptime().String()
				}
				return "0"
			}(),
		}
		
		if err, ok := o.startErrors[id]; ok {
			agentStatus.LastError = err.Error()
		}
		if err, ok := o.stopErrors[id]; ok {
			agentStatus.LastError = err.Error()
		}
		
		// Get message queue size if available
		if o.messageBus != nil {
			stats := o.messageBus.GetStats()
			if size, ok := stats.QueueSizes[id]; ok {
				agentStatus.MessageQueue = size
			}
		}
		
		// Count states
		switch agent.GetState() {
		case StateRunning:
			status.RunningAgents++
		case StatePaused:
			status.PausedAgents++
		default:
			status.StoppedAgents++
		}
		
		status.Agents = append(status.Agents, agentStatus)
	}
	
	return status
}

// =============================================================================
// Utility Methods
// =============================================================================

// getStartOrder returns agents in dependency order (dependencies first)
func (o *Orchestrator) getStartOrder() []Agent {
	// Build dependency graph
	graph := make(map[string][]string)
	inDegree := make(map[string]int)
	
	// Initialize
	for id := range o.agents {
		inDegree[id] = 0
		graph[id] = make([]string, 0)
	}
	
	// Populate graph and in-degrees
	for dependent, deps := range o.dependencies {
		for _, dep := range deps {
			graph[dep] = append(graph[dep], dependent)
			inDegree[dependent]++
		}
	}
	
	// Topological sort using Kahn's algorithm
	var result []Agent
	queue := make([]string, 0)
	
	// Find all nodes with in-degree 0
	for id, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, id)
		}
	}
	
	// Process queue
	for len(queue) > 0 {
		// Sort by priority (highest first)
		sort.Slice(queue, func(i, j int) bool {
			return o.agents[queue[i]].GetPriority() < o.agents[queue[j]].GetPriority()
		})
		
		current := queue[0]
		queue = queue[1:]
		
		if agent, ok := o.agents[current]; ok {
			result = append(result, agent)
		}
		
		// Reduce in-degree of neighbors
		for _, neighbor := range graph[current] {
			inDegree[neighbor]--
			if inDegree[neighbor] == 0 {
				queue = append(queue, neighbor)
			}
		}
	}
	
	return result
}

// getStopOrder returns agents in reverse dependency order (dependents first)
func (o *Orchestrator) getStopOrder() []Agent {
	startOrder := o.getStartOrder()
	
	// Reverse the order
	stopOrder := make([]Agent, len(startOrder))
	for i, j := 0, len(startOrder)-1; j >= 0; i, j = i+1, j-1 {
		stopOrder[i] = startOrder[j]
	}
	
	return stopOrder
}

// =============================================================================
// Logging
// =============================================================================

// LogInfo logs an info message
func (o *Orchestrator) LogInfo(msg string) {
	log.Printf("[INFO] Orchestrator: %s", msg)
}

// LogError logs an error message
func (o *Orchestrator) LogError(msg string) {
	log.Printf("[ERROR] Orchestrator: %s", msg)
}

// =============================================================================
// Cleanup
// =============================================================================

// Clear removes all agents from the orchestrator
func (o *Orchestrator) Clear() {
	o.mu.Lock()
	defer o.mu.Unlock()
	
	// Stop all agents
	for _, agent := range o.agents {
		agent.Stop()
	}
	
	o.agents = make(map[string]Agent)
	o.factories = make(map[string]AgentFactory)
	o.dependencies = make(map[string][]string)
	o.startErrors = make(map[string]error)
	o.stopErrors = make(map[string]error)
	o.started = false
}
