package game

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// edgeCounter counts edge_detected messages on the bus.
type edgeCounter struct {
	mu sync.Mutex
	n  int
}

func (c *edgeCounter) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// analystAtArousal starts an arousal analyst whose only sensor is a heart
// rate pinned at bpm, and returns a counter of the edges it emits.
func analystAtArousal(t *testing.T, bpm float64) (*ArousalAnalyst, *edgeCounter) {
	t.Helper()

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	c := &edgeCounter{}
	const watcher = "edge_watcher"
	bus.RegisterAgent(watcher)
	bus.RegisterAgentHandler(watcher, func(msg *core.AgentMessage) {
		if msg.Type == core.MessageEdgeDetected {
			c.mu.Lock()
			c.n++
			c.mu.Unlock()
		}
	})
	bus.Subscribe(watcher, core.MessageEdgeDetected)

	a := NewArousalAnalyst()
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	a.SetSensorCallbacks(
		func() (float64, error) { return bpm, nil },
		nil, nil, nil, nil, nil,
	)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = a.Stop() })
	return a, c
}

// An edge is a moment, not a state.
//
// The analysis loop runs every 100ms. Sustained high arousal must not count
// as a new edge ten times a second: every edge_detected drives the
// consequence director, which on wired hardware means a TENS shock.
func TestSustainedArousalDoesNotEmitAnEdgeEveryTick(t *testing.T) {
	_, edges := analystAtArousal(t, 210) // (210-40)/180 = 0.94 normalised

	time.Sleep(1200 * time.Millisecond)

	got := edges.count()
	t.Logf("edges emitted while arousal was held high for 1.2s: %d", got)
	if got > 3 {
		t.Errorf("sustained arousal emitted %d edges in 1.2 seconds; an edge is a moment, not a state", got)
	}
}

// And the crossing itself must be reported.
func TestCrossingIntoHighArousalEmitsAnEdge(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	c := &edgeCounter{}
	const watcher = "edge_watcher2"
	bus.RegisterAgent(watcher)
	bus.RegisterAgentHandler(watcher, func(msg *core.AgentMessage) {
		if msg.Type == core.MessageEdgeDetected {
			c.mu.Lock()
			c.n++
			c.mu.Unlock()
		}
	})
	bus.Subscribe(watcher, core.MessageEdgeDetected)

	var mu sync.Mutex
	bpm := 60.0 // calm
	a := NewArousalAnalyst()
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	a.SetSensorCallbacks(
		func() (float64, error) { mu.Lock(); defer mu.Unlock(); return bpm, nil },
		nil, nil, nil, nil, nil,
	)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = a.Stop() }()

	time.Sleep(400 * time.Millisecond)
	if n := c.count(); n != 0 {
		t.Fatalf("calm arousal emitted %d edges", n)
	}

	// Now climb past the edge threshold.
	mu.Lock()
	bpm = 210
	mu.Unlock()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && c.count() == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if c.count() == 0 {
		t.Errorf("crossing into high arousal emitted no edge at all (level reached %.3f)", a.GetCurrentLevel())
	}
}

// The sensors must keep mattering.
//
// calculateArousalLevel computed a level from the sensors, then - once
// levelHistory had filled the moving-average window - threw it away and
// replaced it with the mean of levelHistory. levelHistory holds the OUTPUT,
// so from that point the level was an average of its own past averages and
// the sensors contributed nothing at all.
func TestTheSensorStillMattersAfterTheWindowFills(t *testing.T) {
	var mu sync.Mutex
	bpm := 40.0 // the bottom of the sensor's range

	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	a := NewArousalAnalyst()
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	a.SetSensorCallbacks(
		func() (float64, error) { mu.Lock(); defer mu.Unlock(); return bpm, nil },
		nil, nil, nil, nil, nil,
	)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = a.Stop() }()

	// Let the window (10 samples at 100ms) fill well past full.
	time.Sleep(1800 * time.Millisecond)
	low := a.GetCurrentLevel()

	// Now peg the sensor at the top and give it plenty of time.
	mu.Lock()
	bpm = 220
	mu.Unlock()
	time.Sleep(3 * time.Second)
	high := a.GetCurrentLevel()

	t.Logf("sensor at minimum -> %.3f ; sensor at maximum -> %.3f", low, high)
	if high < 0.8 {
		t.Errorf("the sensor went from its minimum to its MAXIMUM and the level only reached %.3f: the reading is not getting through", high)
	}
	if high-low < 0.5 {
		t.Errorf("level moved only %.3f across the sensor's entire range", high-low)
	}
}
