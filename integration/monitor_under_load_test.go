package integration

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/game"
)

// The monitor pinging an idle harness proves only that nobody has wedged yet.
// Every deadlock found in this codebase appeared while an agent was doing its
// job, not while it sat still. So: run a real session, push the traffic a
// session actually produces through it, and ask the monitor afterwards.
//
// This is the report that is worth acting on.
func TestEveryAgentStaysResponsiveThroughARealSession(t *testing.T) {
	mon, agents, bus := realHarness(t)

	// Find the game director and start the first real game, the way the live
	// page does.
	var director *game.GameDirector
	for _, a := range agents {
		if d, ok := a.(*game.GameDirector); ok {
			director = d
		}
	}
	if director == nil {
		t.Fatal("no game director in the harness")
	}

	if _, err := director.CreateGame(game.GetGameConfigPreset("edge_training")); err != nil {
		t.Fatalf("CreateGame: %v", err)
	}

	// The traffic a session makes: edges, motion, fluid readings.
	for n := 1; n <= 8; n++ {
		send := func(mt core.MessageType, payload map[string]any) {
			msg := core.NewAgentMessage(mt, "operator").WithPayload(payload)
			done := make(chan struct{})
			go func() { defer close(done); _ = bus.Broadcast(msg) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("broadcasting %s (round %d) never returned: an agent is wedged and it blocks the sender", mt, n)
			}
		}

		send(core.MessageEdgeDetected, map[string]any{"edgeNumber": n, "intensity": 0.6})
		send(core.MessageFluidData, map[string]any{"sensorId": "s1", "value": 0.5})
		send(core.MessageMotionData, map[string]any{"intensity": 0.4, "pattern": "thrust"})
		time.Sleep(50 * time.Millisecond)
	}

	// Now ask the monitor. Ping twice: the first establishes the round, the
	// second catches anyone who stopped answering during the session.
	for i := 0; i < 2; i++ {
		if err := mon.Ping(); err != nil {
			t.Fatalf("Ping: %v", err)
		}
		time.Sleep(300 * time.Millisecond)
	}

	h := mon.GetHealth()
	for _, a := range h.Agents {
		state := "responsive"
		if !a.Responsive {
			state = "NOT RESPONDING"
		}
		t.Logf("%-22s %-15s replies=%d missed=%d last=%s",
			a.ID, state, a.Replies, a.MissedPings, a.LastLatency.Round(time.Microsecond))
	}
	t.Logf("bus: sent=%d received=%d dropped=%d",
		h.Bus.MessagesSent, h.Bus.MessagesReceived, h.Bus.MessagesDropped)

	if len(h.Unresponsive) > 0 {
		t.Fatalf("after a real session these agents stopped answering: %v", h.Unresponsive)
	}
	if !h.OK {
		t.Fatalf("health is not OK after a real session: %v", h.Problems)
	}
}
