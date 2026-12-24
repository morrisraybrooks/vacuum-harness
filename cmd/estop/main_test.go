package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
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

// TestSimulateModeHasPumpChannel pins that estop claims a pump PWM channel,
// so its "owns every output line" contract stays true now that pin 18 is a
// PWM channel rather than a GPIO line.
func TestSimulateModeHasPumpChannel(t *testing.T) {
	s, err := build(simConfig(t))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer s.Close()
	if s.pump == nil {
		t.Fatal("simulate mode has no pump PWM channel; estop no longer zeroes pump duty")
	}
	if _, ok := s.pump.(*gpio.FakePWM); !ok {
		t.Fatalf("simulate mode pump is %T, want *gpio.FakePWM", s.pump)
	}
}

// TestLatchZeroesPumpDuty checks both halves of the cut: enable Low is the
// guarantee, duty 0 is the reinforcement.
func TestLatchZeroesPumpDuty(t *testing.T) {
	s, err := build(simConfig(t))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer s.Close()

	p, ok := s.pump.(*gpio.FakePWM)
	if !ok {
		t.Fatalf("pump is %T, want *gpio.FakePWM", s.pump)
	}
	if err := s.act.SetPumpDuty(0.8); err != nil {
		t.Fatalf("SetPumpDuty: %v", err)
	}

	s.latch.Trigger(estop.ReasonButton, "test")

	chip, ok := s.chip.(*gpio.FakeChip)
	if !ok {
		t.Fatalf("chip is %T, want *gpio.FakeChip", s.chip)
	}
	if chip.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("pump enable still High after latch trip")
	}
	if p.Duty() != 0 {
		t.Errorf("pump duty = %v after latch trip, want 0", p.Duty())
	}
}

// TestVentWithDrivesTheSafeState covers the one-shot vent used by
// ExecStopPost: claim, vent, zero duty, release, exit.
func TestVentWithDrivesTheSafeState(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	if err := ventWith(c, p); err != nil {
		t.Fatalf("ventWith: %v", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("pump enable not Low after a one-shot vent")
	}
	if c.State(actuator.PinSol2) != gpio.High {
		t.Error("outer vent not open after a one-shot vent")
	}
	if p.Duty() != 0 {
		t.Errorf("pump duty = %v after a one-shot vent, want 0", p.Duty())
	}
}

// TestVentWithZeroesDutyEvenWhenLinesAreClaimed is the case that actually
// happens on the device: the estop daemon already owns every GPIO line, so
// this cannot claim them. The PWM channel is not exclusive and IS the thing
// that outlives a dead process, so it must still be zeroed — and the call
// must not report failure, because the lines have an owner holding them safe.
func TestVentWithZeroesDutyEvenWhenLinesAreClaimed(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	held, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := held.SetPumpDuty(0.9); err != nil {
		t.Fatal(err)
	}

	if err := ventWith(c, p); err != nil {
		t.Fatalf("ventWith with lines already claimed = %v, want nil", err)
	}
	if p.Duty() != 0 {
		t.Errorf("pump duty = %v, want 0 — the channel outlives the process and must be zeroed", p.Duty())
	}
}

// TestVentWithoutAPumpChannelStillVents: a missing PWM channel must never
// stop the vent, because enable-low is the authoritative cut.
func TestVentWithoutAPumpChannelStillVents(t *testing.T) {
	c := gpio.NewFakeChip()
	if err := ventWith(c, nil); err != nil {
		t.Fatalf("ventWith with no pump channel: %v", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("pump enable not Low")
	}
}
