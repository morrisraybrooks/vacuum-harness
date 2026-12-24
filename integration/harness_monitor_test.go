package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/dialogue"
	"github.com/morris/vacuum-agents/fluid"
	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/monitoring"
	"github.com/morris/vacuum-agents/motion"
	"github.com/morris/vacuum-agents/safety"
)

// realHarness builds the agents exactly as cmd/server does, on one bus, with
// the SystemMonitor watching them. No fakes: these are the seven agents that
// run on the machine.
func realHarness(t *testing.T) (*monitoring.SystemMonitor, []core.Agent, *core.MessageBus) {
	t.Helper()

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	agents := []core.Agent{
		dialogue.NewDialogueAgent(),
		fluid.NewFluidAnalyst(),
		game.NewGameDirector(),
		game.NewArousalAnalyst(),
		motion.NewMotionJudgeAgent(),
		safety.NewSafetyGuardianAgent(),
		game.NewConsequenceDirector(),
	}

	mon := monitoring.NewSystemMonitor()
	// Point host readings at a root with nothing in it, so this test is about
	// the agents and never fails because of the machine it runs on.
	mon.SetVitalsRoot(t.TempDir())

	all := append(append([]core.Agent{}, agents...), mon)
	for _, a := range all {
		a.SetMessageBus(bus)
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
		if err := a.Start(); err != nil {
			t.Fatalf("Start %s: %v", a.GetID(), err)
		}
		agent := a
		t.Cleanup(func() { _ = agent.Stop() })
	}

	for _, a := range agents {
		mon.Watch(a.GetID())
	}

	return mon, agents, bus
}

// The whole point of the monitor: ask the real harness whether it is alive
// and get a straight answer about every agent in it.
func TestTheMonitorSeesEveryAgentInTheRealHarness(t *testing.T) {
	mon, agents, _ := realHarness(t)

	if err := mon.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	// Replies arrive during the broadcast, but give the bus a tick anyway.
	time.Sleep(200 * time.Millisecond)

	h := mon.GetHealth()

	if len(h.Unresponsive) > 0 {
		t.Errorf("agents did not answer: %v", h.Unresponsive)
	}
	if got, want := len(h.Agents), len(agents); got != want {
		t.Errorf("the monitor reports %d agents, want %d", got, want)
	}

	for _, a := range h.Agents {
		if !a.Responsive {
			t.Errorf("%s: not responsive", a.ID)
			continue
		}
		if a.Replies == 0 {
			t.Errorf("%s: marked responsive with no replies recorded", a.ID)
		}
		t.Logf("%-22s responsive, replied in %s", a.ID, a.LastLatency.Round(time.Microsecond))
	}

	if !h.OK {
		t.Errorf("health is not OK: %v", h.Problems)
	}
	if !h.Bus.Available || h.Bus.MessagesSent == 0 {
		t.Errorf("the bus reported no traffic: %+v", h.Bus)
	}
	t.Logf("bus: sent=%d received=%d dropped=%d agents=%d",
		h.Bus.MessagesSent, h.Bus.MessagesReceived, h.Bus.MessagesDropped, h.Bus.RegisteredAgents)
}

// An agent that has been stopped must be reported as not answering. This is
// the shape of the real failure: the agent is still registered, still
// present, and silent.
func TestAStoppedAgentIsReportedNotAnswering(t *testing.T) {
	mon, agents, _ := realHarness(t)

	// Stop one and keep its id.
	victim := agents[0]
	if err := victim.Stop(); err != nil {
		t.Fatalf("Stop %s: %v", victim.GetID(), err)
	}

	// Enough pings to exhaust the miss budget.
	for i := 0; i < monitoring.MissedPingsBeforeUnresponsive+1; i++ {
		if err := mon.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
		time.Sleep(60 * time.Millisecond)
	}

	h := mon.GetHealth()

	var found bool
	for _, id := range h.Unresponsive {
		if id == victim.GetID() {
			found = true
		}
	}
	if !found {
		t.Errorf("%s was stopped but is not listed as unresponsive; unresponsive = %v",
			victim.GetID(), h.Unresponsive)
	}
	if h.OK {
		t.Error("health reported OK with a stopped agent in the harness")
	}

	var said bool
	for _, p := range h.Problems {
		if strings.Contains(p, victim.GetID()) {
			said = true
			t.Logf("reported: %s", p)
		}
	}
	if !said {
		t.Errorf("no problem mentions %s: %v", victim.GetID(), h.Problems)
	}
}

// The failure that actually happened: the bus delivers to nobody. Every
// agent is fine, and every one of them looks dead, because none can reply.
func TestASilentBusShowsUpAsEveryAgentQuiet(t *testing.T) {
	mon := monitoring.NewSystemMonitor()
	mon.SetVitalsRoot(t.TempDir())

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	mon.SetMessageBus(bus)
	if err := mon.Initialize(core.DefaultAgentConfig(mon.GetID(), mon.GetName(), mon.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := mon.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mon.Stop()

	// Watch agents that are not on this bus at all: nothing can answer.
	mon.Watch("dialogue_agent", "game_director", "safety_guardian")

	for i := 0; i < monitoring.MissedPingsBeforeUnresponsive+1; i++ {
		if err := mon.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
		time.Sleep(30 * time.Millisecond)
	}

	h := mon.GetHealth()
	if len(h.Unresponsive) != 3 {
		t.Errorf("unresponsive = %v, want all three", h.Unresponsive)
	}
	if h.OK {
		t.Error("health reported OK while nothing on the bus could answer")
	}
	t.Logf("problems: %v", h.Problems)
}

// The monitor pings from inside SendMessage, which holds its own read lock
// while the bus delivers, so the replies land while that lock is held. If
// the pong handler took the agent's write lock the monitor would deadlock
// against itself - and it is the one agent that must never wedge.
func TestTheMonitorDoesNotWedgeItselfOnItsOwnReplies(t *testing.T) {
	mon, _, _ := realHarness(t)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 20; i++ {
			_ = mon.Ping()
			_ = mon.GetHealth()
		}
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("20 ping/health rounds did not finish: the monitor is wedged on its own replies")
	}
}
