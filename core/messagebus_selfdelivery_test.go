package core

import (
	"sync/atomic"
	"testing"
	"time"
)

// An agent must not receive its own broadcast. Agents emit an event and also
// subscribe to it so that OTHER agents can request the same thing: the game
// director emits MessageSafetyVeto from inside PauseGame, and handles
// MessageSafetyVeto by calling PauseGame. Delivering its own emission back to
// it re-entered PauseGame while it still held its lock, and the session hung.
func TestABroadcastIsNotDeliveredBackToItsSender(t *testing.T) {
	bus := NewMessageBus(DefaultMessageBusConfig())
	defer bus.Stop()

	var sawOwn, sawOther int64

	bus.RegisterAgentHandler("speaker", func(msg *AgentMessage) {
		atomic.AddInt64(&sawOwn, 1)
	})
	bus.Subscribe("speaker", MessageSafetyVeto)

	bus.RegisterAgentHandler("listener", func(msg *AgentMessage) {
		atomic.AddInt64(&sawOther, 1)
	})
	bus.Subscribe("listener", MessageSafetyVeto)

	if err := bus.Broadcast(NewAgentMessage(MessageSafetyVeto, "speaker")); err != nil {
		t.Fatalf("Broadcast: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	if got := atomic.LoadInt64(&sawOther); got != 1 {
		t.Errorf("the other agent received %d copies, want 1", got)
	}
	if got := atomic.LoadInt64(&sawOwn); got != 0 {
		t.Errorf("the sender received its own broadcast %d times, want 0", got)
	}
}

// A message addressed to a specific agent still arrives, sender or not.
func TestADirectedMessageReachesItsReceiver(t *testing.T) {
	bus := NewMessageBus(DefaultMessageBusConfig())
	defer bus.Stop()

	got := make(chan string, 4)
	bus.RegisterAgentHandler("target", func(msg *AgentMessage) {
		got <- string(msg.Type)
	})

	msg := NewAgentMessage(MessagePing, "sender").WithReceiver("target")
	if err := bus.Send(msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("a directed message never reached its receiver")
	}
}
