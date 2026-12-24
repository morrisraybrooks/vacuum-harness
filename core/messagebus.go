// Package core provides the message bus for inter-agent communication
package core

import (
	"container/heap"
	"fmt"
	"sync"
	"time"
)

// MessageHandler is a function that handles messages
type MessageHandler func(*AgentMessage)

// =============================================================================
// Message Queue
// =============================================================================

// messageItem represents a message in the priority queue
type messageItem struct {
	message  *AgentMessage
	priority int // Lower value = higher priority
	index    int // The index of the item in the heap
}

// messageQueue implements heap.Interface
type messageQueue []*messageItem

func (q messageQueue) Len() int { return len(q) }

func (q messageQueue) Less(i, j int) bool {
	return q[i].priority < q[j].priority
}

func (q messageQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index = i
	q[j].index = j
}

func (q *messageQueue) Push(x interface{}) {
	n := len(*q)
	item := x.(*messageItem)
	item.index = n
	*q = append(*q, item)
}

func (q *messageQueue) Pop() interface{} {
	old := *q
	n := len(old)
	item := old[n-1]
	old[n-1] = nil  // avoid memory leak
	item.index = -1 // for safety
	*q = old[0 : n-1]
	return item
}

// =============================================================================
// Message Bus
// =============================================================================

// MessageBus provides publish/subscribe message passing between agents
type MessageBus struct {
	mu sync.RWMutex

	// Message queues for each agent
	queues map[string]*messageQueue

	// Subscribers for each message type
	subscribers map[MessageType][]string

	// Wildcard subscribers (receive all messages)
	wildcardSubscribers []string

	// Global message handlers
	globalHandlers []MessageHandler

	// Statistics
	messagesSent     uint64
	messagesReceived uint64
	messagesDropped  uint64

	// Settings
	maxQueueSize  int
	processRate   time.Duration
	stopChan      chan struct{}
	processorDone chan struct{}

	// Agent registration
	registeredAgents map[string]bool

	// How to reach each agent. deliverMessage used to call only
	// globalHandlers, and nothing in the codebase ever called
	// AddGlobalHandler, so the bus delivered every message to nobody: each
	// agent's OnMessage handlers were unreachable and BaseAgent.HandleMessage
	// was never called at all. The agents could not hear one another.
	agentHandlers map[string]MessageHandler
}

// delivery is one handler and the message to hand it. Collected under the
// bus lock, run outside it: a handler may broadcast in response, and Send
// holds b.mu, so calling handlers in place would deadlock the bus.
type delivery struct {
	handler MessageHandler
	msg     *AgentMessage
}

func runDeliveries(ds []delivery) {
	for _, d := range ds {
		d.handler(d.msg)
	}
}

// MessageBusConfig holds configuration for the message bus
type MessageBusConfig struct {
	MaxQueueSize int           // Maximum messages per queue
	ProcessRate  time.Duration // Time between processing cycles
	BufferSize   int           // Size of message channel buffer
}

// DefaultMessageBusConfig returns a default configuration
func DefaultMessageBusConfig() MessageBusConfig {
	return MessageBusConfig{
		MaxQueueSize: 1000,
		ProcessRate:  10 * time.Millisecond, // 100Hz
		BufferSize:   100,
	}
}

// NewMessageBus creates a new message bus with the given configuration
func NewMessageBus(config MessageBusConfig) *MessageBus {
	if config.MaxQueueSize <= 0 {
		config.MaxQueueSize = 1000
	}
	if config.ProcessRate <= 0 {
		config.ProcessRate = 10 * time.Millisecond
	}

	bus := &MessageBus{
		queues:              make(map[string]*messageQueue),
		subscribers:         make(map[MessageType][]string),
		wildcardSubscribers: make([]string, 0),
		globalHandlers:      make([]MessageHandler, 0),
		maxQueueSize:        config.MaxQueueSize,
		processRate:         config.ProcessRate,
		stopChan:            make(chan struct{}),
		processorDone:       make(chan struct{}),
		registeredAgents:    make(map[string]bool),
		agentHandlers:       make(map[string]MessageHandler),
	}

	// Start the message processor
	go bus.processMessages()

	return bus
}

// processMessages continuously processes messages from the queues
func (b *MessageBus) processMessages() {
	defer close(b.processorDone)

	ticker := time.NewTicker(b.processRate)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			b.processAll()
		case <-b.stopChan:
			return
		}
	}
}

// processAll processes messages for all agents
func (b *MessageBus) processAll() {
	b.mu.Lock()
	var ds []delivery
	for agentID, queue := range b.queues {
		if queue.Len() > 0 {
			ds = append(ds, b.collectAgentQueueLocked(agentID, queue)...)
		}
	}
	b.mu.Unlock()

	// Outside the lock, for the same reason as Send.
	runDeliveries(ds)
}

// processAgentQueue processes messages for a specific agent
func (b *MessageBus) collectAgentQueueLocked(agentID string, queue *messageQueue) []delivery {
	var ds []delivery
	// Process up to maxQueueSize messages at once
	for i := 0; i < b.maxQueueSize && queue.Len() > 0; i++ {
		item := heap.Pop(queue).(*messageItem)
		ds = append(ds, b.collectDeliveriesLocked(item.message)...)
		b.messagesReceived++
	}
	return ds
}

// deliverMessage delivers a message to its intended recipients
// collectDeliveriesLocked works out who should receive msg. It only builds
// the list; runDeliveries calls the handlers once b.mu is released.
func (b *MessageBus) collectDeliveriesLocked(msg *AgentMessage) []delivery {
	var out []delivery

	addFor := func(agentID string) {
		if !b.isAgentRegistered(agentID) {
			return
		}
		// Never hand a broadcast back to whoever sent it. Agents emit an
		// event and subscribe to the same type so that OTHER agents can ask
		// for that action; the game director emits MessageGamePaused from
		// inside PauseGame and handles MessageGamePaused by calling
		// PauseGame. Delivering its own emission re-entered the method that
		// was still holding the lock, and the session hung.
		if agentID == msg.Sender {
			return
		}
		msgCopy := *msg
		msgCopy.Receiver = agentID
		if h, ok := b.agentHandlers[agentID]; ok && h != nil {
			out = append(out, delivery{handler: h, msg: &msgCopy})
		}
		for _, h := range b.globalHandlers {
			out = append(out, delivery{handler: h, msg: &msgCopy})
		}
	}

	// A message addressed to one agent goes only to that agent.
	if msg.Receiver != "" {
		if !b.isAgentRegistered(msg.Receiver) {
			b.messagesDropped++
			return nil
		}
		if h, ok := b.agentHandlers[msg.Receiver]; ok && h != nil {
			out = append(out, delivery{handler: h, msg: msg})
		}
		for _, h := range b.globalHandlers {
			out = append(out, delivery{handler: h, msg: msg})
		}
		return out
	}

	// Broadcast: everyone subscribed to this type, then wildcards. An agent
	// that is both gets it once.
	seen := make(map[string]bool)
	for _, agentID := range b.subscribers[msg.Type] {
		if seen[agentID] {
			continue
		}
		seen[agentID] = true
		addFor(agentID)
	}
	for _, agentID := range b.wildcardSubscribers {
		if seen[agentID] {
			continue
		}
		seen[agentID] = true
		addFor(agentID)
	}

	return out
}

// =============================================================================
// Message Sending
// =============================================================================

// Send sends a message to a specific agent or broadcasts to all
func (b *MessageBus) Send(msg *AgentMessage) error {
	b.mu.Lock()

	b.messagesSent++

	// If broadcast
	if msg.Receiver == "" {
		ds := b.collectDeliveriesLocked(msg)
		b.messagesReceived += uint64(len(ds))
		b.mu.Unlock()
		// Outside the lock: a handler may broadcast in reply.
		runDeliveries(ds)
		return nil
	}

	// If specific receiver
	if !b.isAgentRegistered(msg.Receiver) {
		b.messagesDropped++
		b.mu.Unlock()
		return nil
	}

	// Add to receiver's queue
	queue, ok := b.queues[msg.Receiver]
	if !ok {
		queue = &messageQueue{}
		b.queues[msg.Receiver] = queue
	}

	// Convert priority to heap priority
	heapPriority := int(msg.Priority)

	item := &messageItem{
		message:  msg,
		priority: heapPriority,
	}

	heap.Push(queue, item)

	// If queue is getting too large, drop old messages
	if queue.Len() > b.maxQueueSize {
		// Remove oldest messages
		for queue.Len() > b.maxQueueSize {
			heap.Pop(queue)
			b.messagesDropped++
		}
	}

	b.mu.Unlock()
	return nil
}

// Broadcast sends a message to all subscribers of the message type
func (b *MessageBus) Broadcast(msg *AgentMessage) error {
	msgCopy := *msg
	msgCopy.Receiver = "" // Clear receiver for broadcast
	return b.Send(&msgCopy)
}

// SendToType sends a message to all agents that handle this message type
func (b *MessageBus) SendToType(msgType MessageType, payload interface{}, sender string) error {
	msg := NewAgentMessage(msgType, sender).
		WithPayload(payload)
	return b.Broadcast(msg)
}

// SendToAgent sends a message to a specific agent
func (b *MessageBus) SendToAgent(receiver string, msgType MessageType, payload interface{}, sender string) error {
	msg := NewAgentMessage(msgType, sender).
		WithReceiver(receiver).
		WithPayload(payload)
	return b.Send(msg)
}

// =============================================================================
// Subscription Management
// =============================================================================

// Subscribe subscribes an agent to a message type
func (b *MessageBus) Subscribe(agentID string, msgType MessageType) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.registerAgent(agentID)
	b.subscribers[msgType] = append(b.subscribers[msgType], agentID)
}

// Unsubscribe unsubscribes an agent from a message type
func (b *MessageBus) Unsubscribe(agentID string, msgType MessageType) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.unsubscribe(agentID, msgType)
}

// unsubscribe removes one subscription. The caller must hold b.mu.
//
// sync.RWMutex is not reentrant, so anything already holding the lock calls
// this rather than Unsubscribe. The same split already exists for
// registerAgent and isAgentRegistered.
func (b *MessageBus) unsubscribe(agentID string, msgType MessageType) {
	subscribers, ok := b.subscribers[msgType]
	if !ok {
		return
	}
	newSubscribers := make([]string, 0, len(subscribers))
	for _, id := range subscribers {
		if id != agentID {
			newSubscribers = append(newSubscribers, id)
		}
	}
	b.subscribers[msgType] = newSubscribers
}

// SubscribeAll subscribes an agent to all message types (wildcard)
func (b *MessageBus) SubscribeAll(agentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.registerAgent(agentID)
	b.wildcardSubscribers = append(b.wildcardSubscribers, agentID)
}

// UnsubscribeAll unsubscribes an agent from all messages
func (b *MessageBus) UnsubscribeAll(agentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.unsubscribeAll(agentID)
}

// unsubscribeAll removes every subscription for an agent. The caller must
// hold b.mu.
func (b *MessageBus) unsubscribeAll(agentID string) {
	// Remove from all type-specific subscriptions.
	for msgType := range b.subscribers {
		b.unsubscribe(agentID, msgType)
	}

	// Remove from wildcard.
	newWildcards := make([]string, 0, len(b.wildcardSubscribers))
	for _, id := range b.wildcardSubscribers {
		if id != agentID {
			newWildcards = append(newWildcards, id)
		}
	}
	b.wildcardSubscribers = newWildcards
}

// =============================================================================
// Global Handlers
// =============================================================================

// RegisterAgentHandler tells the bus how to reach an agent. BaseAgent calls
// this when it is given a bus; without it the bus has an agent's id but no
// way to hand it a message.
func (b *MessageBus) RegisterAgentHandler(agentID string, handler MessageHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.registerAgent(agentID)
	b.agentHandlers[agentID] = handler
}

// AddGlobalHandler adds a global message handler
func (b *MessageBus) AddGlobalHandler(handler MessageHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.globalHandlers = append(b.globalHandlers, handler)
}

// RemoveGlobalHandler removes a global message handler
func (b *MessageBus) RemoveGlobalHandler(handler MessageHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	newHandlers := make([]MessageHandler, 0, len(b.globalHandlers))
	for _, h := range b.globalHandlers {
		// Use reflection to compare function pointers
		if fmt.Sprintf("%p", h) != fmt.Sprintf("%p", handler) {
			newHandlers = append(newHandlers, h)
		}
	}
	b.globalHandlers = newHandlers
}

// =============================================================================
// Agent Registration
// =============================================================================

// RegisterAgent registers an agent with the bus
func (b *MessageBus) RegisterAgent(agentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.registerAgent(agentID)
}

// UnregisterAgent unregisters an agent from the bus
func (b *MessageBus) unregisterAgentHandler(agentID string) {
	delete(b.agentHandlers, agentID)
}

func (b *MessageBus) UnregisterAgent(agentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.registeredAgents, agentID)
	b.unsubscribeAll(agentID)
	b.unregisterAgentHandler(agentID)

	// Remove the agent's queue
	if _, ok := b.queues[agentID]; ok {
		delete(b.queues, agentID)
	}
}

func (b *MessageBus) registerAgent(agentID string) {
	b.registeredAgents[agentID] = true
}

func (b *MessageBus) isAgentRegistered(agentID string) bool {
	return b.registeredAgents[agentID]
}

// =============================================================================
// Statistics
// =============================================================================

// Stats holds message bus statistics
type MessageBusStats struct {
	MessagesSent     uint64
	MessagesReceived uint64
	MessagesDropped  uint64
	QueueSizes       map[string]int
	Subscribers      map[MessageType]int
	WildcardCount    int
	RegisteredAgents int
}

// GetStats returns current statistics
func (b *MessageBus) GetStats() MessageBusStats {
	b.mu.RLock()
	defer b.mu.RUnlock()

	stats := MessageBusStats{
		MessagesSent:     b.messagesSent,
		MessagesReceived: b.messagesReceived,
		MessagesDropped:  b.messagesDropped,
		QueueSizes:       make(map[string]int),
		Subscribers:      make(map[MessageType]int),
		WildcardCount:    len(b.wildcardSubscribers),
		RegisteredAgents: len(b.registeredAgents),
	}

	for agentID, queue := range b.queues {
		stats.QueueSizes[agentID] = queue.Len()
	}

	for msgType, subs := range b.subscribers {
		stats.Subscribers[msgType] = len(subs)
	}

	return stats
}

// ResetStats resets the statistics
func (b *MessageBus) ResetStats() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messagesSent = 0
	b.messagesReceived = 0
	b.messagesDropped = 0
}

// =============================================================================
// Lifecycle
// =============================================================================

// Stop stops the message bus
func (b *MessageBus) Stop() {
	close(b.stopChan)
	<-b.processorDone
}

// Wait waits for the message bus to stop
func (b *MessageBus) Wait() {
	<-b.processorDone
}
