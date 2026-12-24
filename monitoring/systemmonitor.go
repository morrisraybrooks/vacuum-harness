// Package monitoring provides the SystemMonitor agent: it watches whether
// the other agents are still answering, whether the message bus is carrying
// anything, and whether the host itself is in trouble.
//
// It exists because this system's real failure mode is silence. A deadlocked
// agent does not crash and does not log; it stops answering while holding a
// lock, and everything that touches it stops too. A message bus that
// delivers to nobody looks exactly like a quiet session. Neither shows up in
// a CPU graph. So the monitor's first job is liveness: ping every agent, time
// the reply, and say plainly which ones have gone quiet.
package monitoring

import (
	"fmt"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// Defaults for the watchdog.
const (
	DefaultPingInterval = 2 * time.Second
	// MissedPingsBeforeUnresponsive is how many pings an agent may miss
	// before it is called unresponsive. One missed reply can be scheduling;
	// three in a row is a wedged agent.
	MissedPingsBeforeUnresponsive = 3
	// SlowReplyThreshold is when a reply is late enough to be worth saying.
	SlowReplyThreshold = 500 * time.Millisecond
)

// AgentHealth is what the monitor knows about one agent.
type AgentHealth struct {
	ID          string        `json:"id"`
	Responsive  bool          `json:"responsive"`
	LastReplyAt time.Time     `json:"lastReplyAt"`
	LastLatency time.Duration `json:"lastLatency"`
	MissedPings int           `json:"missedPings"`
	Replies     int           `json:"replies"`
	Slow        bool          `json:"slow"`
}

// Health is the whole picture: the agents, the bus and the host.
type Health struct {
	OK           bool          `json:"ok"`
	Problems     []string      `json:"problems"`
	Agents       []AgentHealth `json:"agents"`
	Unresponsive []string      `json:"unresponsive"`
	Vitals       Vitals        `json:"vitals"`
	Bus          BusHealth     `json:"bus"`
	CheckedAt    time.Time     `json:"checkedAt"`
}

// BusHealth is the message bus seen from outside.
type BusHealth struct {
	Available        bool   `json:"available"`
	MessagesSent     uint64 `json:"messagesSent"`
	MessagesReceived uint64 `json:"messagesReceived"`
	MessagesDropped  uint64 `json:"messagesDropped"`
	RegisteredAgents int    `json:"registeredAgents"`
}

// SystemMonitor watches the other agents and the host.
type SystemMonitor struct {
	*core.BaseAgent

	// state guards this agent's own data, and is deliberately NOT
	// BaseAgent's mutex.
	//
	// BaseAgent.SendMessage takes the sender's read lock and holds it while
	// the bus delivers. A ping therefore comes back as a pong while this
	// agent still holds its own read lock, and a pong handler that wanted
	// BaseAgent's write lock would deadlock the monitor against itself -
	// the one agent that must never wedge.
	state sync.Mutex

	watching   map[string]*AgentHealth
	pendingAt  map[string]time.Time
	vitalsRoot string
	interval   time.Duration

	stopWatch chan struct{}

	// sendInFlight is true while a ping broadcast has not come back. On this
	// bus a broadcast runs every handler before returning, so a deadlocked
	// agent keeps it from ever returning; see Ping.
	sendInFlight bool
}

// NewSystemMonitor creates the monitor.
func NewSystemMonitor() *SystemMonitor {
	return &SystemMonitor{
		BaseAgent: core.NewBaseAgent(
			"system_monitor",
			"SystemMonitor",
			"Watches agent liveness, message bus throughput and host health",
		),
		watching:   make(map[string]*AgentHealth),
		pendingAt:  make(map[string]time.Time),
		vitalsRoot: "/",
		interval:   DefaultPingInterval,
	}
}

// Initialize registers the pong handler.
func (m *SystemMonitor) Initialize(config core.AgentConfig) error {
	if err := m.BaseAgent.Initialize(config); err != nil {
		return err
	}

	m.OnMessage(core.MessagePong, func(msg *core.AgentMessage) {
		m.recordReply(msg.Sender, time.Now())
	})

	m.LogInfo("SystemMonitor initialized")
	return nil
}

// Start begins the watchdog loop.
func (m *SystemMonitor) Start() error {
	if err := m.BaseAgent.Start(); err != nil {
		return err
	}

	m.state.Lock()
	if m.stopWatch == nil {
		m.stopWatch = make(chan struct{})
		go m.watchLoop(m.stopWatch, m.interval)
	}
	m.state.Unlock()

	m.LogInfo("SystemMonitor started - watching agent liveness")
	return nil
}

// Stop ends the watchdog loop.
func (m *SystemMonitor) Stop() error {
	m.state.Lock()
	if m.stopWatch != nil {
		close(m.stopWatch)
		m.stopWatch = nil
	}
	m.state.Unlock()

	return m.BaseAgent.Stop()
}

// SetVitalsRoot points host readings at a different filesystem root. Tests
// use it; on the Pi it stays "/".
func (m *SystemMonitor) SetVitalsRoot(root string) {
	m.state.Lock()
	defer m.state.Unlock()
	m.vitalsRoot = root
}

// SetPingInterval sets how often agents are pinged. It takes effect at the
// next Start.
func (m *SystemMonitor) SetPingInterval(d time.Duration) {
	m.state.Lock()
	defer m.state.Unlock()
	if d > 0 {
		m.interval = d
	}
}

// Watch tells the monitor which agents to expect replies from. An agent that
// is never watched is never missed, so this is what turns silence into a
// finding.
func (m *SystemMonitor) Watch(agentIDs ...string) {
	m.state.Lock()
	defer m.state.Unlock()

	for _, id := range agentIDs {
		if id == "" || id == m.GetID() {
			continue
		}
		if _, ok := m.watching[id]; !ok {
			// Unproven until it answers: an agent that never replies must
			// not start life looking healthy.
			m.watching[id] = &AgentHealth{ID: id, Responsive: false}
		}
	}
}

// WatchOrchestrator watches every agent the orchestrator knows about except
// this one.
func (m *SystemMonitor) WatchOrchestrator(o *core.Orchestrator) {
	if o == nil {
		return
	}
	for _, id := range o.GetAgentIDs() {
		m.Watch(id)
	}
}

// Unwatch stops expecting an agent.
func (m *SystemMonitor) Unwatch(agentID string) {
	m.state.Lock()
	defer m.state.Unlock()
	delete(m.watching, agentID)
	delete(m.pendingAt, agentID)
}

// Ping asks every watched agent to answer, and counts a miss against anyone
// who has not answered the previous ping yet.
func (m *SystemMonitor) Ping() error {
	now := time.Now()

	m.state.Lock()
	for id, h := range m.watching {
		// Still owing a reply from last time: that is a miss.
		if _, outstanding := m.pendingAt[id]; outstanding {
			h.MissedPings++
			if h.MissedPings >= MissedPingsBeforeUnresponsive {
				h.Responsive = false
			}
		}
		m.pendingAt[id] = now
	}
	m.state.Unlock()

	// Broadcast outside our own lock. BaseAgent.SendMessage takes the read
	// lock and holds it through delivery, and the replies arrive inside that
	// call.
	if m.GetMessageBus() == nil {
		return fmt.Errorf("monitoring: no message bus configured")
	}

	// Send the ping WITHOUT waiting for it.
	//
	// Delivery on this bus is synchronous: Send runs every subscriber's
	// handler before it returns. An agent deadlocked inside its handler
	// therefore blocks whoever sent to it - and if that is the monitor, the
	// monitor hangs on the very agent it is supposed to be reporting. The
	// watchdog went down with its subject, which made it blind to the one
	// failure it exists to catch.
	//
	// A watchdog must never be stoppable by the thing it watches. The round
	// is already recorded above, so the send's result tells us nothing the
	// next round will not: an agent that does not answer is a miss whether
	// the send returned or not.
	if !m.beginSend() {
		// The previous ping is still stuck inside a wedged handler. Starting
		// another would leak a second blocked goroutine for the same agent
		// and tell us nothing new, so the miss recorded above stands alone.
		// Go cannot kill a blocked goroutine, so one per wedge is the floor.
		return nil
	}

	// Take the bus now and send on it directly, rather than through
	// BaseAgent.SendMessage.
	//
	// SendMessage holds this agent's read lock for the whole of delivery.
	// Doing that on a background goroutine means Stop can never get the
	// write lock while a ping is in flight, and if the ping is in flight
	// forever - a wedged agent - the monitor can never be stopped at all.
	// Worse, the pong comes back through this same agent and wants the read
	// lock again, which a waiting writer blocks: Stop and the reply deadlock
	// against each other. Sending on the bus holds no lock of ours.
	bus := m.GetMessageBus()
	go func() {
		defer m.endSend()
		_ = bus.Broadcast(core.NewAgentMessage(core.MessagePing, m.GetID()))
	}()
	return nil
}

// beginSend claims the right to start a ping broadcast, and reports whether
// the caller got it. It is false while an earlier broadcast is still blocked
// inside a wedged agent's handler.
func (m *SystemMonitor) beginSend() bool {
	m.state.Lock()
	defer m.state.Unlock()
	if m.sendInFlight {
		return false
	}
	m.sendInFlight = true
	return true
}

func (m *SystemMonitor) endSend() {
	m.state.Lock()
	m.sendInFlight = false
	m.state.Unlock()
}

// recordReply notes that an agent answered.
func (m *SystemMonitor) recordReply(agentID string, at time.Time) {
	if agentID == "" {
		return
	}

	m.state.Lock()
	defer m.state.Unlock()

	h, ok := m.watching[agentID]
	if !ok {
		// An agent nobody asked to watch still proves it is alive; record it
		// rather than discard the evidence.
		h = &AgentHealth{ID: agentID}
		m.watching[agentID] = h
	}

	if sentAt, outstanding := m.pendingAt[agentID]; outstanding {
		h.LastLatency = at.Sub(sentAt)
		h.Slow = h.LastLatency >= SlowReplyThreshold
		delete(m.pendingAt, agentID)
	}

	h.Replies++
	h.LastReplyAt = at
	h.MissedPings = 0
	h.Responsive = true
}

// GetHealth reports everything the monitor knows.
func (m *SystemMonitor) GetHealth() Health {
	m.state.Lock()
	root := m.vitalsRoot
	agents := make([]AgentHealth, 0, len(m.watching))
	var unresponsive []string
	for _, h := range m.watching {
		agents = append(agents, *h)
		if !h.Responsive {
			unresponsive = append(unresponsive, h.ID)
		}
	}
	m.state.Unlock()

	h := Health{
		Agents:       agents,
		Unresponsive: unresponsive,
		Vitals:       ReadVitals(root),
		CheckedAt:    time.Now(),
	}

	if bus := m.GetMessageBus(); bus != nil {
		s := bus.GetStats()
		h.Bus = BusHealth{
			Available:        true,
			MessagesSent:     s.MessagesSent,
			MessagesReceived: s.MessagesReceived,
			MessagesDropped:  s.MessagesDropped,
			RegisteredAgents: s.RegisteredAgents,
		}
	}

	h.Problems = problemsFor(h)
	h.OK = len(h.Problems) == 0
	return h
}

// problemsFor turns the readings into plain sentences. Only things that were
// actually measured can raise a problem.
func problemsFor(h Health) []string {
	var problems []string

	for _, id := range h.Unresponsive {
		problems = append(problems, fmt.Sprintf("%s is not answering", id))
	}
	for _, a := range h.Agents {
		if a.Responsive && a.Slow {
			problems = append(problems, fmt.Sprintf("%s is slow to answer (%s)", a.ID, a.LastLatency.Round(time.Millisecond)))
		}
	}

	if h.Bus.Available && h.Bus.MessagesDropped > 0 {
		problems = append(problems, fmt.Sprintf("the message bus has dropped %d messages", h.Bus.MessagesDropped))
	}

	if h.Vitals.CPUTempAvailable && h.Vitals.CPUHot {
		problems = append(problems, fmt.Sprintf("the CPU is hot (%.1fC)", h.Vitals.CPUTempC))
	}
	if h.Vitals.MemAvailable && h.Vitals.MemLow {
		problems = append(problems, fmt.Sprintf("memory is low (%.0f MB of %.0f MB free)", h.Vitals.MemAvailMB, h.Vitals.MemTotalMB))
	}

	return problems
}

// watchLoop pings on a ticker until stopped.
func (m *SystemMonitor) watchLoop(stop <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if err := m.Ping(); err != nil {
				m.LogWarning(fmt.Sprintf("SystemMonitor could not ping: %v", err))
			}
		}
	}
}

// GetCapabilities describes the agent.
func (m *SystemMonitor) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessagePing,
			core.MessagePong,
		},
		ProvidedServices: []string{
			"agent_liveness",
			"message_bus_health",
			"host_vitals",
		},
		IsSingleton: true,
	}
}
