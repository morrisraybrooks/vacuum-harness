package core

import (
	"testing"
	"time"
)

// withinTimeout runs fn and reports whether it finished. A deadlocked call
// never returns, so the test must not simply call it and hang.
func withinTimeout(t *testing.T, d time.Duration, fn func()) bool {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

func newTestBus() *MessageBus {
	return NewMessageBus(MessageBusConfig{BufferSize: 16})
}

// stopTestBus stops the bus without hanging the test run. MessageBus.Stop
// waits for the processor goroutine, and that goroutine blocks on the same
// lock this suite is testing — so a failing test must not wait on it.
func stopTestBus(t *testing.T, b *MessageBus) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); b.Stop() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Log("MessageBus.Stop did not return within 2s; the processor is wedged")
	}
}

// TestUnregisterAgentDoesNotDeadlock is the shutdown hang: UnregisterAgent
// took the bus lock and then called UnsubscribeAll, which took it again.
// sync.RWMutex is not reentrant, so the process wedged on SIGTERM and needed
// SIGKILL.
func TestUnregisterAgentDoesNotDeadlock(t *testing.T) {
	b := newTestBus()
	defer stopTestBus(t, b)

	b.RegisterAgent("motion_judge")
	b.Subscribe("motion_judge", MessageType("motion.detected"))
	b.SubscribeAll("motion_judge")

	if !withinTimeout(t, 2*time.Second, func() { b.UnregisterAgent("motion_judge") }) {
		t.Fatal("UnregisterAgent deadlocked: it holds the bus lock and re-locks via UnsubscribeAll")
	}
}

// TestUnsubscribeAllDoesNotDeadlock is the inner instance of the same bug:
// UnsubscribeAll holds the lock and calls Unsubscribe, which re-locks.
func TestUnsubscribeAllDoesNotDeadlock(t *testing.T) {
	b := newTestBus()
	defer stopTestBus(t, b)

	b.RegisterAgent("safety_guardian")
	b.Subscribe("safety_guardian", MessageType("pressure.high"))
	b.Subscribe("safety_guardian", MessageType("pressure.low"))

	if !withinTimeout(t, 2*time.Second, func() { b.UnsubscribeAll("safety_guardian") }) {
		t.Fatal("UnsubscribeAll deadlocked: it holds the bus lock and re-locks via Unsubscribe")
	}
}

// TestUnregisterAgentActuallyUnsubscribes: the fix must not just stop
// deadlocking, it must still do the work.
func TestUnregisterAgentActuallyUnsubscribes(t *testing.T) {
	b := newTestBus()
	defer stopTestBus(t, b)

	const id = "dialogue"
	mt := MessageType("speech.request")
	b.RegisterAgent(id)
	b.Subscribe(id, mt)
	b.SubscribeAll(id)

	if !withinTimeout(t, 2*time.Second, func() { b.UnregisterAgent(id) }) {
		t.Fatal("UnregisterAgent deadlocked")
	}

	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.registeredAgents[id] {
		t.Error("agent still registered after UnregisterAgent")
	}
	for _, s := range b.subscribers[mt] {
		if s == id {
			t.Error("agent still in type subscribers after UnregisterAgent")
		}
	}
	for _, s := range b.wildcardSubscribers {
		if s == id {
			t.Error("agent still in wildcard subscribers after UnregisterAgent")
		}
	}
	if _, ok := b.queues[id]; ok {
		t.Error("agent queue still present after UnregisterAgent")
	}
}
