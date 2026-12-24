package integration

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// Observed by hand against a running cmd/server: after the first game had
// started and the dialogue agent had spoken once, POST /api/v1/emit/edge
// never returned and no further line was ever spoken. Health still answered,
// so the HTTP server was fine; something in the agent graph was not.
//
// This reproduces it against the real seven-agent harness.
func TestBroadcastingToTheFullHarnessKeepsReturning(t *testing.T) {
	_, _, bus := realHarness(t)

	emit := func(n int) bool {
		done := make(chan struct{})
		go func() {
			defer close(done)
			msg := core.NewAgentMessage(core.MessageEdgeDetected, "operator").
				WithPayload(map[string]any{"edgeNumber": n, "intensity": 0.6})
			_ = bus.Broadcast(msg)
		}()
		select {
		case <-done:
			return true
		case <-time.After(5 * time.Second):
			return false
		}
	}

	for n := 1; n <= 6; n++ {
		if !emit(n) {
			t.Fatalf("broadcasting edge %d never returned: an agent is wedged and it blocks the sender", n)
		}
		time.Sleep(150 * time.Millisecond)
	}

	// And the bus must still carry traffic afterwards.
	if !emit(7) {
		t.Fatal("the bus stopped carrying traffic")
	}
}
