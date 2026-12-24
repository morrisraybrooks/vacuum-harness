package monitoring

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// stopWatcher records emergency_stop broadcasts seen on the bus.
type stopWatcher struct {
	mu    sync.Mutex
	stops []map[string]any
}

func (w *stopWatcher) seen() []map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]map[string]any{}, w.stops...)
}

func watchStops(t *testing.T, bus *core.MessageBus) *stopWatcher {
	t.Helper()
	w := &stopWatcher{}
	const id = "stop_watcher"
	bus.RegisterAgent(id)
	bus.RegisterAgentHandler(id, func(msg *core.AgentMessage) {
		if msg.Type != core.MessageEmergencyStop {
			return
		}
		var body map[string]any
		_ = msg.GetPayload(&body)
		w.mu.Lock()
		w.stops = append(w.stops, body)
		w.mu.Unlock()
	})
	bus.Subscribe(id, core.MessageEmergencyStop)
	return w
}

// monitorWithSilentAgent returns a monitor watching an agent id that nothing
// answers for, so every ping is a miss.
func monitorWithSilentAgent(t *testing.T) (*SystemMonitor, *core.MessageBus, *stopWatcher) {
	t.Helper()
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	w := watchStops(t, bus)

	m := NewSystemMonitor()
	m.SetVitalsRoot(t.TempDir())
	m.SetMessageBus(bus)
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	bus.RegisterAgent("silent_agent")
	m.Watch("silent_agent")
	return m, bus, w
}

func pingUntilUnresponsive(t *testing.T, m *SystemMonitor) {
	t.Helper()
	for i := 0; i < MissedPingsBeforeUnresponsive+2; i++ {
		if err := m.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
		time.Sleep(60 * time.Millisecond)
	}
}

// Reporting a dead agent is not enough on a machine that applies vacuum. When
// an agent stops answering, the monitor must say so on the bus in the one way
// the safety guardian acts on: an emergency stop.
func TestAnUnresponsiveAgentTriggersAnEmergencyStop(t *testing.T) {
	m, _, w := monitorWithSilentAgent(t)
	pingUntilUnresponsive(t, m)

	stops := w.seen()
	if len(stops) == 0 {
		t.Fatal("an agent stopped answering and no emergency stop was raised")
	}
	got := stops[0]
	if got["reason"] != string(reasonSoftwareCrash) {
		t.Errorf("reason = %v, want %q", got["reason"], reasonSoftwareCrash)
	}
	desc, _ := got["description"].(string)
	if desc == "" || !contains(desc, "silent_agent") {
		t.Errorf("the stop does not name the agent that died: %q", desc)
	}
	t.Logf("stop raised: %v", got)
}

// One outage is one stop. Pinging every two seconds must not raise a new
// emergency stop every two seconds: the guardian latches on the first, and a
// repeating alarm buries whatever else is on the bus.
func TestOneOutageRaisesOneStop(t *testing.T) {
	m, _, w := monitorWithSilentAgent(t)
	pingUntilUnresponsive(t, m)
	first := len(w.seen())

	for i := 0; i < 5; i++ {
		_ = m.Ping()
		time.Sleep(60 * time.Millisecond)
	}

	if got := len(w.seen()); got != first {
		t.Errorf("a single outage raised %d stops, want %d", got, first)
	}
}

// A healthy harness must never raise one.
func TestAResponsiveAgentNeverTriggersAStop(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()
	w := watchStops(t, bus)

	const id = "healthy_agent"
	bus.RegisterAgent(id)
	bus.RegisterAgentHandler(id, func(msg *core.AgentMessage) {
		if msg.Type == core.MessagePing {
			_ = bus.Send(core.NewAgentMessage(core.MessagePong, id).WithReceiver(msg.Sender))
		}
	})
	bus.Subscribe(id, core.MessagePing)

	m := NewSystemMonitor()
	m.SetVitalsRoot(t.TempDir())
	m.SetMessageBus(bus)
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	m.Watch(id)

	for i := 0; i < MissedPingsBeforeUnresponsive+3; i++ {
		_ = m.Ping()
		time.Sleep(60 * time.Millisecond)
	}

	if got := len(w.seen()); got != 0 {
		t.Fatalf("a healthy agent raised %d emergency stops", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
