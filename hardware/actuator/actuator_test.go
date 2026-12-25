package actuator_test

import (
	"errors"
	"testing"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

func newActuator(t *testing.T) (*actuator.Actuator, *gpio.FakeChip) {
	t.Helper()
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, c
}

// TestEnterFullVentStateFinalPinLevels pins the safe state from spec 5.5,
// ported from HardwareManager::enterFullVentState and
// ActuatorControl::emergencyStop.
func TestEnterFullVentStateFinalPinLevels(t *testing.T) {
	a, c := newActuator(t)
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("EnterFullVentState: %v", err)
	}

	want := []struct {
		name  string
		pin   int
		level gpio.Level
	}{
		// Electrical off first.
		{"TENS_ENABLE", actuator.PinTENSEnable, gpio.Low},
		{"TENS_PWM", actuator.PinTENSPWM, gpio.Low},
		{"URETHRAL_ENABLE", actuator.PinUrethralEnable, gpio.Low},
		{"URETHRAL_PWM", actuator.PinUrethralPWM, gpio.Low},
		// Pulser and pump off.
		{"PULSER_PWM", actuator.PinPulserPWM, gpio.Low},
		{"PUMP_ENABLE", actuator.PinPumpEnable, gpio.Low},
		// PUMP_PWM (pin 18) is deliberately absent: it is no longer a GPIO
		// line, so asserting its level here would read the fake chip's zero
		// value and pass without testing anything. What it protected — the
		// vent zeroing pump amplitude — is covered by
		// TestVentZeroesDutyAndEnable in pump_test.go, against the PWM channel.
		// Vents open.
		{"SOL2_outer_vent", actuator.PinSol2, gpio.High},
		{"SOL3_tank_vent", actuator.PinSol3, gpio.High},
		{"SOL5_clitoral_vent", actuator.PinSol5, gpio.High},
		// Vacuum feeds closed.
		{"SOL1_outer_vacuum", actuator.PinSol1, gpio.Low},
		{"SOL4_clitoral_vacuum", actuator.PinSol4, gpio.Low},
	}
	for _, w := range want {
		if got := c.State(w.pin); got != w.level {
			t.Errorf("%s (pin %d) = %v, want %v", w.name, w.pin, got, w.level)
		}
	}
}

// TestEnterFullVentStateOrdering pins the order, which is part of the safety
// contract: electrical before pneumatic, vents open before feeds close.
func TestEnterFullVentStateOrdering(t *testing.T) {
	a, c := newActuator(t)
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("EnterFullVentState: %v", err)
	}

	writes := c.Writes()
	idx := func(pin int) int {
		for i, w := range writes {
			if w.Offset == pin {
				return i
			}
		}
		t.Fatalf("pin %d was never written during EnterFullVentState", pin)
		return -1
	}

	if idx(actuator.PinTENSEnable) > idx(actuator.PinPulserPWM) {
		t.Error("TENS must be cut before the pulser: electrical safety first")
	}
	if idx(actuator.PinUrethralEnable) > idx(actuator.PinPulserPWM) {
		t.Error("urethral stim must be cut before the pulser")
	}
	if idx(actuator.PinPulserPWM) > idx(actuator.PinPumpEnable) {
		t.Error("pulser must stop before the pump")
	}

	lastVent := 0
	for _, p := range []int{actuator.PinSol2, actuator.PinSol3, actuator.PinSol5} {
		if i := idx(p); i > lastVent {
			lastVent = i
		}
	}
	for _, p := range []int{actuator.PinSol1, actuator.PinSol4} {
		if idx(p) < lastVent {
			t.Errorf("vacuum valve pin %d closed before every vent was opened", p)
		}
	}
}

func TestEnterFullVentStateIsIdempotent(t *testing.T) {
	a, c := newActuator(t)
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("first EnterFullVentState: %v", err)
	}
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("second EnterFullVentState: %v", err)
	}
	if c.State(actuator.PinSol2) != gpio.High || c.State(actuator.PinSol1) != gpio.Low {
		t.Error("second call changed the safe state")
	}
}

// TestEnterFullVentStateReportsWriteErrorButCompletesSequence is the one that
// matters when a solenoid driver fails: the remaining valves must still be
// driven. Abandoning the vent halfway is worse than reporting the error.
func TestEnterFullVentStateReportsWriteErrorButCompletesSequence(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	defer a.Close()

	boom := errors.New("solenoid driver fault")
	c.SetWriteError(actuator.PinSol2, boom)

	err = a.EnterFullVentState()
	if err == nil {
		t.Fatal("EnterFullVentState = nil error, want the SOL2 write error")
	}
	if !errors.Is(err, boom) {
		t.Errorf("EnterFullVentState error = %v, want it to wrap %v", err, boom)
	}

	// Everything after the failed write must still have been driven.
	for _, p := range []int{actuator.PinSol3, actuator.PinSol5} {
		if c.State(p) != gpio.High {
			t.Errorf("pin %d = Low after a SOL2 failure, want High: the vent was abandoned", p)
		}
	}
	for _, p := range []int{actuator.PinSol1, actuator.PinSol4} {
		if c.State(p) != gpio.Low {
			t.Errorf("pin %d = High after a SOL2 failure, want Low: the vent was abandoned", p)
		}
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("pump still enabled after a SOL2 failure")
	}
}

func TestNewRequestsEveryLineLowAndRefusesDuplicates(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	defer a.Close()

	for _, p := range actuator.OutputPins() {
		if c.State(p) != gpio.Low {
			t.Errorf("pin %d initial level = High, want Low", p)
		}
	}
	// A second actuator on the same chip must fail: one owner per line.
	if _, err := actuator.New(c); err == nil {
		t.Error("second actuator.New on the same chip = nil error, want an error")
	}
}

func TestCloseReleasesLines(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := actuator.New(c); err != nil {
		t.Errorf("actuator.New after Close = %v, want nil", err)
	}
}

// The outer-chamber valves, added for the anti-detachment monitor. High is
// open, the same polarity the vent sequence uses.
func TestOuterChamberValvesDriveTheRightPinsAndPolarity(t *testing.T) {
	a, c := newActuator(t)

	if err := a.SetOuterVacuumValve(true); err != nil {
		t.Fatalf("SetOuterVacuumValve(true): %v", err)
	}
	if err := a.SetOuterVentValve(false); err != nil {
		t.Fatalf("SetOuterVentValve(false): %v", err)
	}
	if got := c.State(actuator.PinSol1); got != gpio.High {
		t.Errorf("SOL1 outer vacuum = %v, want High (open)", got)
	}
	if got := c.State(actuator.PinSol2); got != gpio.Low {
		t.Errorf("SOL2 outer vent = %v, want Low (closed)", got)
	}

	if err := a.SetOuterVentValve(true); err != nil {
		t.Fatalf("SetOuterVentValve(true): %v", err)
	}
	if got := c.State(actuator.PinSol2); got != gpio.High {
		t.Errorf("SOL2 outer vent = %v, want High (open)", got)
	}
}

// A full vent must reopen the outer vent whatever the valve calls left behind.
// This is the ordering the anti-detachment monitor depends on.
func TestAFullVentOverridesAClosedOuterVent(t *testing.T) {
	a, c := newActuator(t)

	if err := a.SetOuterVacuumValve(true); err != nil {
		t.Fatalf("SetOuterVacuumValve: %v", err)
	}
	if err := a.SetOuterVentValve(false); err != nil {
		t.Fatalf("SetOuterVentValve: %v", err)
	}
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("EnterFullVentState: %v", err)
	}
	if got := c.State(actuator.PinSol2); got != gpio.High {
		t.Errorf("after a full vent SOL2 = %v, want High: the vent must win", got)
	}
	if got := c.State(actuator.PinSol1); got != gpio.Low {
		t.Errorf("after a full vent SOL1 = %v, want Low", got)
	}
}

// A closed actuator refuses valve calls rather than writing to released lines.
func TestValveCallsOnAClosedActuatorAreRefused(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := a.SetOuterVentValve(false); err == nil {
		t.Error("closing the vent on a closed actuator was accepted")
	}
	if err := a.SetOuterVacuumValve(true); err == nil {
		t.Error("opening vacuum on a closed actuator was accepted")
	}
}
