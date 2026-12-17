package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

// C1: the default socket must live inside the directory the systemd unit
// creates. ProtectSystem=strict makes /run read-only; only the
// RuntimeDirectory is writable, so a socket directly in /run cannot be bound
// and the binary crash-loops with no emergency stop.
func TestDefaultSocketIsInsideTheRuntimeDirectory(t *testing.T) {
	const wantDir = "/run/estop/"
	if !strings.HasPrefix(defaultSocket, wantDir) {
		t.Errorf("defaultSocket = %q, want it under %q (RuntimeDirectory=estop)",
			defaultSocket, wantDir)
	}
}

// C2: the reset socket is a convenience, not a safety function. Its failure
// must not take the button watcher down with it.
func TestResetServerFailureDoesNotStopTheWatchers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config{
		simulate: true,
		// A path in a directory that does not exist: Listen fails immediately.
		socket: filepath.Join(t.TempDir(), "no-such-dir", "estop.sock"),
	}
	started := make(chan *system, 1)
	cfg.onReady = func(s *system) { started <- s }

	go run(ctx, cfg)

	var s *system
	select {
	case s = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("system never became ready")
	}

	// Give the failing reset server time to die.
	time.Sleep(100 * time.Millisecond)

	chip := s.chip.(*gpio.FakeChip)
	chip.SetInputActive(21, true)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s.latch.Latched() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !s.latch.Latched() {
		t.Fatal("button press did nothing: the reset server's failure killed the watchers")
	}
	if chip.State(actuator.PinSol2) != gpio.High {
		t.Error("machine did not vent")
	}
}
