package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

func simConfig(t *testing.T) config {
	t.Helper()
	return config{
		simulate: true,
		socket:   filepath.Join(t.TempDir(), "estop.sock"),
	}
}

func TestSimulateModeStartsAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := run(ctx, simConfig(t))
		done <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("run returned %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not return within 2s of cancellation")
	}
}

func TestSimulateModeTriggersOnFakeButton(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := simConfig(t)
	started := make(chan *system, 1)
	cfg.onReady = func(s *system) { started <- s }

	go run(ctx, cfg)

	var s *system
	select {
	case s = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("system never became ready")
	}

	chip, ok := s.chip.(*gpio.FakeChip)
	if !ok {
		t.Fatalf("simulate mode chip is %T, want *gpio.FakeChip", s.chip)
	}
	chip.SetInputActive(21, true)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s.latch.Latched() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !s.latch.Latched() {
		t.Fatal("fake button press did not trip the latch")
	}

	// The machine must have reached the spec 5.5 safe state.
	for _, c := range []struct {
		name  string
		pin   int
		level gpio.Level
	}{
		{"SOL2 vent", actuator.PinSol2, gpio.High},
		{"SOL3 tank vent", actuator.PinSol3, gpio.High},
		{"SOL5 vent", actuator.PinSol5, gpio.High},
		{"SOL1 vacuum", actuator.PinSol1, gpio.Low},
		{"SOL4 vacuum", actuator.PinSol4, gpio.Low},
		{"pump", actuator.PinPumpEnable, gpio.Low},
		{"TENS", actuator.PinTENSEnable, gpio.Low},
	} {
		if got := chip.State(c.pin); got != c.level {
			t.Errorf("%s (pin %d) = %v, want %v", c.name, c.pin, got, c.level)
		}
	}
}

func TestShutdownEntersSafeState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	cfg := simConfig(t)
	started := make(chan *system, 1)
	cfg.onReady = func(s *system) { started <- s }

	done := make(chan error, 1)
	go func() { _, err := run(ctx, cfg); done <- err }()

	var s *system
	select {
	case s = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("system never became ready")
	}
	chip := s.chip.(*gpio.FakeChip)

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("run did not return")
	}

	// An orderly shutdown still vents: leaving the chambers under vacuum
	// because the process exited cleanly would be the wrong failure mode.
	if chip.State(actuator.PinSol2) != gpio.High {
		t.Error("outer vent not open after shutdown")
	}
	if chip.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("pump still enabled after shutdown")
	}
}
