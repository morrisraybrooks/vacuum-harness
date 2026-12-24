package integration

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/monitoring"
)

// wedgedAgent is an agent that deadlocks: its message handler takes a lock
// that is never released, exactly like every reentrant-lock bug found in this
// codebase. It answers nothing, ever, from the moment it wedges.
type wedgedAgent struct {
	*core.BaseAgent
	mu     sync.Mutex
	wedge  chan struct{}
	wedged bool
}

func newWedgedAgent() *wedgedAgent {
	a := &wedgedAgent{
		BaseAgent: core.NewBaseAgent("wedged_agent", "Wedged", "An agent that deadlocks"),
		wedge:     make(chan struct{}),
	}
	return a
}

func (a *wedgedAgent) Initialize(cfg core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(cfg); err != nil {
		return err
	}
	// Answer pings normally, until told to wedge.
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		a.mu.Lock()
		w := a.wedged
		a.mu.Unlock()
		if w {
			// The deadlock: block forever inside the handler.
			<-a.wedge
			return
		}
		pong := core.NewAgentMessage(core.MessagePong, a.GetID()).WithReceiver(msg.Sender)
		_ = a.GetMessageBus().Send(pong)
	})
	return nil
}

func (a *wedgedAgent) Wedge() {
	a.mu.Lock()
	a.wedged = true
	a.mu.Unlock()
}

// Unwedge releases the blocked handler so the test can shut down. There is no
// production equivalent: Go cannot unblock a goroutine stuck in a deadlock,
// which is exactly why the monitor must not wait on one.
func (a *wedgedAgent) Unwedge() {
	a.mu.Lock()
	if a.wedged {
		a.wedged = false
		close(a.wedge)
	}
	a.mu.Unlock()
}

func (a *wedgedAgent) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{SupportedMessageTypes: []core.MessageType{core.MessagePing}}
}

// The monitor exists to tell Morris which agent stopped answering. If a
// wedged agent can stop the monitor from reporting at all, the monitor is
// blind to the one failure it was built for.
func TestTheMonitorReportsAWedgedAgentInsteadOfHanging(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	victim := newWedgedAgent()
	mon := monitoring.NewSystemMonitor()
	mon.SetVitalsRoot(t.TempDir())

	for _, a := range []core.Agent{victim, mon} {
		a.SetMessageBus(bus)
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
		if err := a.Start(); err != nil {
			t.Fatalf("Start %s: %v", a.GetID(), err)
		}
	}
	defer func() { _ = mon.Stop() }()
	mon.Watch(victim.GetID())

	// Healthy first, so we know the wiring works.
	if err := mon.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if len(mon.GetHealth().Unresponsive) != 0 {
		t.Fatal("the victim was unresponsive before it was wedged")
	}

	victim.Wedge()
	// Let the blocked ping goroutine go at teardown, or bus.Stop waits on it.
	defer victim.Unwedge()

	// Ping a wedged agent. This must RETURN, and it must return quickly.
	done := make(chan error, 1)
	go func() { done <- mon.Ping() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Ping never returned once an agent wedged: the monitor cannot report the failure it exists to detect")
	}

	// And after enough missed pings, it must say so by name.
	for i := 0; i < monitoring.MissedPingsBeforeUnresponsive+1; i++ {
		go func() { _ = mon.Ping() }()
		time.Sleep(150 * time.Millisecond)
	}

	h := mon.GetHealth()
	var named bool
	for _, id := range h.Unresponsive {
		if id == victim.GetID() {
			named = true
		}
	}
	if !named {
		t.Fatalf("the monitor did not name the wedged agent. Unresponsive=%v OK=%v problems=%v",
			h.Unresponsive, h.OK, h.Problems)
	}
	t.Logf("monitor correctly reported: unresponsive=%v problems=%v", h.Unresponsive, h.Problems)
}
