package integration

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/monitoring"
)

// A KNOWN LIMITATION, recorded rather than hidden.
//
// One deadlocked agent silences queued traffic for every other agent, so the
// monitor reports healthy agents as unresponsive too.
//
// The cause is in the bus, not the monitor. A directed message goes onto the
// receiver's queue, and every queue is drained by a single goroutine running
// core.runDeliveries, which is a plain sequential loop:
//
//	for _, d := range ds { d.handler(d.msg) }
//
// A handler that never returns stops that loop, and nothing queued for anyone
// else is ever delivered. The monitor's pings are then genuinely never
// received, so "unresponsive" is not a lie - it is just not specific enough
// to tell you WHICH agent died.
//
// What it does not do is miss the failure: the first agent to wedge is still
// named, an emergency stop is still raised, and the machine is still vented.
// See TestAWedgedAgentVentsTheMachine.
//
// Fixing it properly means giving each agent its own delivery worker so one
// blocked handler cannot stall the others, while keeping per-agent ordering.
// That is an architectural change to the bus and has not been made.
func TestOneWedgedAgentCurrentlySilencesQueuedTrafficForEveryone(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	const healthy = "healthy_agent"
	bus.RegisterAgent(healthy)
	bus.RegisterAgentHandler(healthy, func(msg *core.AgentMessage) {
		if msg.Type == core.MessagePing {
			_ = bus.Send(core.NewAgentMessage(core.MessagePong, healthy).WithReceiver(msg.Sender))
		}
	})
	bus.Subscribe(healthy, core.MessagePing)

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
	mon.Watch(healthy)

	// While nothing is wedged, the healthy agent answers and stays healthy.
	for i := 0; i < MissedPingsPlus(2); i++ {
		_ = mon.Ping()
		time.Sleep(80 * time.Millisecond)
	}
	for _, id := range mon.GetHealth().Unresponsive {
		if id == healthy {
			t.Fatalf("the healthy agent was reported dead before anything wedged")
		}
	}

	victim.Wedge()
	defer victim.Unwedge()

	for i := 0; i < MissedPingsPlus(3); i++ {
		_ = mon.Ping()
		time.Sleep(80 * time.Millisecond)
	}

	h := mon.GetHealth()
	t.Logf("after one agent wedged, unresponsive = %v", h.Unresponsive)

	var sawVictim bool
	for _, id := range h.Unresponsive {
		if id == victim.GetID() {
			sawVictim = true
		}
	}
	if !sawVictim {
		t.Error("the agent that actually wedged was not reported")
	}
	if len(h.Unresponsive) < 2 {
		t.Log("NOTE: healthy agents are no longer dragged down - the bus " +
			"limitation this test documents may have been fixed. If so, " +
			"tighten this test to assert the healthy agent stays healthy.")
	}
}

// MissedPingsPlus keeps the ping counts in these tests tied to the threshold
// rather than to a magic number.
func MissedPingsPlus(n int) int { return monitoring.MissedPingsBeforeUnresponsive + n }
