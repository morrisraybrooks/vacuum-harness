package monitoring

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

func startedMonitor(t *testing.T) (*SystemMonitor, *core.MessageBus) {
	t.Helper()

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	m := NewSystemMonitor()
	m.SetVitalsRoot(t.TempDir())
	m.SetMessageBus(bus)
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = m.Stop() })
	return m, bus
}

// A replier is the smallest thing that behaves like a live agent: it answers
// ping with pong.
func replier(t *testing.T, bus *core.MessageBus, id string) *core.BaseAgent {
	t.Helper()
	a := core.NewBaseAgent(id, id, "a test agent that answers ping")
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(id, id, "")); err != nil {
		t.Fatalf("Initialize %s: %v", id, err)
	}
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		_ = a.SendMessage(core.NewAgentMessage(core.MessagePong, id))
	})
	if err := a.Start(); err != nil {
		t.Fatalf("Start %s: %v", id, err)
	}
	t.Cleanup(func() { _ = a.Stop() })
	return a
}

// A watched agent that has never answered must not start life looking
// healthy: unproven is not the same as well.
func TestAWatchedAgentStartsUnproven(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch("never_seen")

	h := m.GetHealth()
	if len(h.Agents) != 1 || h.Agents[0].Responsive {
		t.Errorf("a never-seen agent is reported responsive: %+v", h.Agents)
	}
	if len(h.Unresponsive) != 1 {
		t.Errorf("unresponsive = %v, want the one watched agent", h.Unresponsive)
	}
}

func TestAnAnsweringAgentIsResponsive(t *testing.T) {
	m, bus := startedMonitor(t)
	replier(t, bus, "live_one")
	m.Watch("live_one")

	if err := m.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	h := m.GetHealth()
	if len(h.Unresponsive) != 0 {
		t.Fatalf("unresponsive = %v, want none", h.Unresponsive)
	}
	if h.Agents[0].Replies == 0 {
		t.Error("no replies recorded for an agent that answered")
	}
	if !h.OK {
		t.Errorf("health not OK: %v", h.Problems)
	}
}

// One missed reply is scheduling noise; the budget must be spent before an
// agent is called dead.
func TestItTakesSeveralMissesToCallAnAgentUnresponsive(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch("silent")

	// Prove the threshold by pinging one short of it after a first reply.
	m.recordReply("silent", time.Now())
	if h := m.GetHealth(); len(h.Unresponsive) != 0 {
		t.Fatalf("an agent that just answered is unresponsive: %v", h.Unresponsive)
	}

	for i := 0; i < MissedPingsBeforeUnresponsive-1; i++ {
		if err := m.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
	}
	if h := m.GetHealth(); len(h.Unresponsive) != 0 {
		t.Errorf("called unresponsive after %d misses, before the budget of %d: %v",
			MissedPingsBeforeUnresponsive-1, MissedPingsBeforeUnresponsive, h.Unresponsive)
	}

	// One more crosses it.
	for i := 0; i < 2; i++ {
		if err := m.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
	}
	if h := m.GetHealth(); len(h.Unresponsive) == 0 {
		t.Error("still responsive after exhausting the miss budget")
	}
}

// An agent that answers again after going quiet must be forgiven.
func TestAnAgentThatComesBackIsResponsiveAgain(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch("flaky")

	for i := 0; i < MissedPingsBeforeUnresponsive+1; i++ {
		if err := m.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
	}
	if h := m.GetHealth(); len(h.Unresponsive) == 0 {
		t.Fatal("the agent never went unresponsive, so recovery is untested")
	}

	m.recordReply("flaky", time.Now())

	h := m.GetHealth()
	if len(h.Unresponsive) != 0 {
		t.Errorf("still unresponsive after answering: %v", h.Unresponsive)
	}
	if h.Agents[0].MissedPings != 0 {
		t.Errorf("MissedPings = %d after a reply, want 0", h.Agents[0].MissedPings)
	}
}

func TestASlowReplyIsReportedWithoutBeingCalledDead(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch("sluggish")

	if err := m.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	// Answer late.
	m.recordReply("sluggish", time.Now().Add(SlowReplyThreshold+100*time.Millisecond))

	h := m.GetHealth()
	if len(h.Unresponsive) != 0 {
		t.Errorf("a slow agent was called unresponsive: %v", h.Unresponsive)
	}
	if !h.Agents[0].Slow {
		t.Error("Slow = false for a reply past the threshold")
	}
	if h.OK {
		t.Error("health OK despite a slow agent")
	}
	var said bool
	for _, p := range h.Problems {
		if strings.Contains(p, "slow") {
			said = true
		}
	}
	if !said {
		t.Errorf("no problem mentions slowness: %v", h.Problems)
	}
}

func TestUnwatchStopsExpectingAnAgent(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch("going_away")
	m.Unwatch("going_away")

	if h := m.GetHealth(); len(h.Agents) != 0 {
		t.Errorf("an unwatched agent is still reported: %+v", h.Agents)
	}
}

// The monitor must never watch itself: it does not receive its own
// broadcasts, so it could never answer and would report itself dead forever.
func TestTheMonitorDoesNotWatchItself(t *testing.T) {
	m, _ := startedMonitor(t)
	m.Watch(m.GetID())

	if h := m.GetHealth(); len(h.Agents) != 0 {
		t.Errorf("the monitor is watching itself: %+v", h.Agents)
	}
}

// Host trouble becomes a problem sentence, and only when it was measured.
func TestAHotCPUBecomesAReportedProblem(t *testing.T) {
	m, _ := startedMonitor(t)

	root := t.TempDir()
	zone := filepath.Join(root, "sys/class/thermal/thermal_zone0")
	if err := os.MkdirAll(zone, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(zone, "temp"), []byte("85000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.SetVitalsRoot(root)

	h := m.GetHealth()
	if h.OK {
		t.Error("health OK with the CPU at 85C")
	}
	var said bool
	for _, p := range h.Problems {
		if strings.Contains(p, "CPU is hot") {
			said = true
			t.Logf("reported: %s", p)
		}
	}
	if !said {
		t.Errorf("no problem mentions the hot CPU: %v", h.Problems)
	}
}

func TestAHealthyHostRaisesNoHostProblems(t *testing.T) {
	m, _ := startedMonitor(t)
	// An empty root: nothing measured, so nothing may be claimed.
	h := m.GetHealth()
	for _, p := range h.Problems {
		if strings.Contains(p, "CPU") || strings.Contains(p, "memory") || strings.Contains(p, "disk") {
			t.Errorf("a host problem was raised from readings never taken: %q", p)
		}
	}
}

func TestDroppedBusMessagesAreReported(t *testing.T) {
	m, bus := startedMonitor(t)

	// A message to an agent that is not registered is dropped by the bus.
	for i := 0; i < 3; i++ {
		_ = bus.Send(core.NewAgentMessage(core.MessagePing, "someone").WithReceiver("nobody_here"))
	}

	h := m.GetHealth()
	if h.Bus.MessagesDropped == 0 {
		t.Skip("this bus did not count the drops; nothing to assert")
	}
	var said bool
	for _, p := range h.Problems {
		if strings.Contains(p, "dropped") {
			said = true
			t.Logf("reported: %s", p)
		}
	}
	if !said {
		t.Errorf("drops were counted but not reported: %v", h.Problems)
	}
}

func TestPingWithoutABusIsAnErrorNotAPanic(t *testing.T) {
	m := NewSystemMonitor()
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := m.Ping(); err == nil {
		t.Error("Ping with no message bus reported success")
	}
}

// watchLoop counts running watchdog loops.
// waitForWatchLoops waits until at least n watchdog loops are visible, or
// gives up. A goroutine is not on the stack the instant `go` is written: the
// runtime has to schedule it. Sampling the count before that happens reads
// zero and makes any later comparison nonsense, which is how this flaked
// under a loaded -race run while passing thirty times on its own.
func waitForWatchLoops(t *testing.T, n int, within time.Duration) int {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if got := watchLoops(); got >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	return watchLoops()
}

func watchLoops() int {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	return strings.Count(string(buf[:n]), "SystemMonitor).watchLoop")
}

// Every other agent in this repository shipped a goroutine that outlived
// Stop. The monitor must not.
func TestStopEndsTheWatchdogLoop(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	before := watchLoops()

	m := NewSystemMonitor()
	m.SetVitalsRoot(t.TempDir())
	m.SetPingInterval(20 * time.Millisecond)
	m.SetMessageBus(bus)
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if watchLoops() <= before {
		t.Fatal("the watchdog loop never started")
	}

	if err := m.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if watchLoops() <= before {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the watchdog loop outlived Stop")
}

// Starting twice must not stack loops.
func TestStartingTwiceDoesNotStackWatchdogs(t *testing.T) {
	m, _ := startedMonitor(t)

	// Wait for the FIRST loop to actually be running before counting, or the
	// count below is taken against a zero that only means "not scheduled yet".
	before := waitForWatchLoops(t, 1, 2*time.Second)
	if before < 1 {
		t.Fatal("the watchdog loop never started")
	}

	_ = m.Start()
	time.Sleep(100 * time.Millisecond)
	if got := watchLoops(); got > before {
		t.Errorf("watchdog loops went from %d to %d on a second Start", before, got)
	}
}

// The loop must actually ping on its own, not only when asked.
func TestTheWatchdogPingsOnItsOwn(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	m := NewSystemMonitor()
	m.SetVitalsRoot(t.TempDir())
	m.SetPingInterval(20 * time.Millisecond)
	m.SetMessageBus(bus)
	if err := m.Initialize(core.DefaultAgentConfig(m.GetID(), m.GetName(), m.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Stop()

	replier(t, bus, "auto_answer")
	m.Watch("auto_answer")

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h := m.GetHealth(); len(h.Agents) == 1 && h.Agents[0].Replies > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("no reply was recorded without calling Ping by hand: the loop is not pinging")
}

func TestCapabilitiesNameWhatItDoes(t *testing.T) {
	m := NewSystemMonitor()
	caps := m.GetCapabilities()
	if len(caps.SupportedMessageTypes) == 0 {
		t.Error("no supported message types")
	}
	if len(caps.ProvidedServices) == 0 {
		t.Error("no provided services")
	}
	if !caps.IsSingleton {
		t.Error("IsSingleton = false: there should be one monitor")
	}
}
