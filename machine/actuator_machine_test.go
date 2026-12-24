package machine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/machine"
)

func TestSetIntensityDrivesDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.4); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 0.4 {
		t.Fatalf("duty = %v, want 0.4", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.High {
		t.Fatal("enable not High after SetIntensity(0.4)")
	}
}

func TestPulseRestoresPreviousDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.3); err != nil {
		t.Fatal(err)
	}
	if err := m.Pulse(0.9, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 0.3 {
		t.Fatalf("duty after pulse = %v, want 0.3 restored", p.Duty())
	}
}

// TestPulseDoesNotRestoreAfterVent is the most important test in this layer:
// without it, an estop latch or an end-of-session vent landing during a pulse
// is silently undone by the restore, re-energizing the pump after a safe state.
func TestPulseDoesNotRestoreAfterVent(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.3); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- m.Pulse(0.9, 200*time.Millisecond) }()
	time.Sleep(50 * time.Millisecond)
	if err := m.SafeState(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Pulse = %v, want nil", err)
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after vent during pulse, want 0 — the vent must win", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable High after vent during pulse")
	}
}

// TestVentDuringPulseIsNotBlocked pins that a safeword never waits out a pulse.
func TestVentDuringPulseIsNotBlocked(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	go func() { _ = m.Pulse(0.9, 2*time.Second) }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if err := m.SafeState(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("SafeState blocked %v behind Pulse; a safeword must not wait out a pulse", d)
	}
}

func TestStimulationMethodsStillNotImplemented(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for name, err := range map[string]error{
		"Tens":       m.Tens(0.5, time.Second),
		"SetPattern": m.SetPattern("wave"),
		"Speak":      m.Speak("hi"),
	} {
		if !errors.Is(err, harness.ErrNotImplemented) {
			t.Fatalf("%s = %v, want ErrNotImplemented", name, err)
		}
	}
}

func TestSafeStateZeroesDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.8); err != nil {
		t.Fatal(err)
	}
	if err := m.SafeState(); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after SafeState, want 0", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable not Low after SafeState")
	}
}

// TestPulseLeavesDutyZeroedWhenAVentIntervened pins the stronger guarantee:
// when the vent generation moved during a pulse, the pulse does not merely
// skip its restore, it drives duty to 0. Skipping alone is not enough — if a
// vent lands between Pulse sampling the generation and Pulse writing its own
// duty, the vent's zero is overwritten by the pulse and skipping the restore
// would leave that duty standing on a vented machine.
func TestPulseLeavesDutyZeroedWhenAVentIntervened(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.3); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- m.Pulse(0.9, 200*time.Millisecond) }()
	time.Sleep(50 * time.Millisecond)
	if err := m.SafeState(); err != nil {
		t.Fatal(err)
	}
	// Re-assert a duty the way a racing pulse would, so "skip the restore"
	// alone would leave it standing.
	if err := p.SetDuty(0.9); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Pulse = %v, want nil", err)
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after a vent intervened, want 0 actively driven", p.Duty())
	}
}

// TestCloseVentsBeforeReleasing pins what Close's doc comment promises. It
// released the actuator lines first, handing back the enable pin while it
// could still be High with duty standing.
func TestCloseVentsBeforeReleasing(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := machine.OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetIntensity(0.8); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("enable still High after Close — the pump was left energized")
	}
	if p.Duty() != 0 {
		t.Errorf("duty = %v after Close, want 0", p.Duty())
	}
	if !p.Closed() {
		t.Error("PWM channel not closed by Close")
	}
	// The actuator's lines must actually be released, or a second machine on
	// the same chip could never be opened.
	if _, err := actuator.New(c); err != nil {
		t.Errorf("lines not released by Close: a second actuator.New failed: %v", err)
	}
}
