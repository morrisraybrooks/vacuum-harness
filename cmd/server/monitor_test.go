package main

import (
	"strings"
	"testing"
	"time"
)

// bootServer brings up the real server exactly as the binary does: real
// message bus, real orchestrator, the real agents, and the monitor among
// them. Nothing here is a fake.
func bootServer(t *testing.T) *Server {
	t.Helper()
	s := NewServer(0) // port 0: the API server is not started in this test
	if err := s.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	t.Cleanup(func() { _ = s.Stop() })
	return s
}

// The question this answers: on the harness as it actually boots, does every
// agent answer the monitor?
//
// This is worth a server-level test rather than a package one because the
// wiring order is load-bearing. The orchestrator attaches the bus during
// RegisterAgent, which runs BEFORE each agent's Initialize installs its
// message handlers. Subscriptions therefore cannot come from SetMessageBus
// alone - they come from OnMessage subscribing as each handler is installed.
// Get that wrong and every agent is silent, which is the exact bug this
// repository already shipped once.
func TestEveryAgentInTheBootedServerAnswersTheMonitor(t *testing.T) {
	s := bootServer(t)

	if s.monitor == nil {
		t.Fatal("the server booted without a SystemMonitor")
	}

	// Host readings are about the machine, not the harness; keep them out.
	s.monitor.SetVitalsRoot(t.TempDir())

	if err := s.orchestrator.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}

	if err := s.monitor.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	time.Sleep(300 * time.Millisecond)

	h := s.monitor.GetHealth()

	if len(h.Agents) == 0 {
		t.Fatal("the monitor is watching nothing")
	}
	for _, a := range h.Agents {
		if !a.Responsive {
			t.Errorf("%s did not answer the monitor", a.ID)
			continue
		}
		t.Logf("%-22s ok, replied in %s", a.ID, a.LastLatency.Round(time.Microsecond))
	}
	if len(h.Unresponsive) > 0 {
		t.Errorf("unresponsive agents on a freshly booted server: %v", h.Unresponsive)
	}
	if !h.OK {
		t.Errorf("health not OK on a freshly booted server: %v", h.Problems)
	}

	t.Logf("bus: sent=%d received=%d dropped=%d registered=%d",
		h.Bus.MessagesSent, h.Bus.MessagesReceived, h.Bus.MessagesDropped, h.Bus.RegisteredAgents)
}

// The monitor must be registered with the orchestrator like any other agent,
// and must not be watching itself.
func TestTheMonitorIsRegisteredAndDoesNotWatchItself(t *testing.T) {
	s := bootServer(t)

	if _, ok := s.orchestrator.GetAgent(s.monitor.GetID()); !ok {
		t.Error("the monitor is not registered with the orchestrator")
	}

	for _, a := range s.monitor.GetHealth().Agents {
		if a.ID == s.monitor.GetID() {
			t.Error("the monitor is watching itself; it cannot answer its own broadcast")
		}
	}
}

// Stopping the server must leave no agent reported as merely slow or quiet:
// it must stop cleanly, monitor included.
func TestTheServerStopsWithTheMonitorRunning(t *testing.T) {
	s := bootServer(t)
	s.monitor.SetVitalsRoot(t.TempDir())

	if err := s.orchestrator.StartAll(); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	if err := s.monitor.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- s.Stop() }()

	select {
	case err := <-done:
		if err != nil && !strings.Contains(err.Error(), "not running") {
			t.Errorf("Stop: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop within 10s with the monitor running")
	}
}
