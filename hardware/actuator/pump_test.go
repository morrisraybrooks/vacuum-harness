package actuator_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

func TestSetPumpDutyRaisesEnableAfterDuty(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.7); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 0.7 {
		t.Fatalf("duty = %v, want 0.7", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.High {
		t.Fatal("enable not High after SetPumpDuty(0.7)")
	}
}

func TestSetPumpDutyZeroDropsEnable(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.7); err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0); err != nil {
		t.Fatal(err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable still High after SetPumpDuty(0)")
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v, want 0", p.Duty())
	}
}

func TestSetPumpDutyNoPWMLineErrors(t *testing.T) {
	a, err := actuator.New(gpio.NewFakeChip())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.5); err == nil {
		t.Fatal("SetPumpDuty with no PWM line = nil, want error")
	}
}

func TestOutputPinsNoLongerClaimsPumpPWM(t *testing.T) {
	for _, p := range actuator.OutputPins() {
		if p == actuator.PinPumpPWM {
			t.Fatal("OutputPins() still contains PinPumpPWM; it belongs to the PWM peripheral")
		}
	}
}

func TestEnableStaysLowWhenDutyWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	p.SetDutyErr(errors.New("sysfs gone"))
	if err := a.SetPumpDuty(0.7); err == nil {
		t.Fatal("SetPumpDuty with failing duty write = nil, want error")
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable raised despite failed duty write")
	}
}

func TestPumpDutyReportsLastSet(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.42); err != nil {
		t.Fatal(err)
	}
	if got := a.PumpDuty(); got != 0.42 {
		t.Fatalf("PumpDuty() = %v, want 0.42", got)
	}
}

func TestVentZeroesDutyAndEnable(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.9); err != nil {
		t.Fatal(err)
	}
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("EnterFullVentState: %v", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable not Low after vent")
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after vent, want 0", p.Duty())
	}
}

// TestVentSucceedsWhenDutyWriteFails and TestVentFailsWhenEnableWriteFails are
// a matched pair: together they pin the invariant that enable-low is the
// authoritative cut and duty-zero is best-effort reinforcement. Inverting
// either one inverts the safety argument this layer rests on.
func TestVentSucceedsWhenDutyWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPumpDuty(0.9); err != nil {
		t.Fatal(err)
	}
	p.SetDutyErr(errors.New("sysfs gone"))
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("vent failed on duty-write error: %v — enable-low is the guarantee, duty-zero is not", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable not Low after vent")
	}
}

func TestVentFailsWhenEnableWriteFails(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	c.SetWriteError(actuator.PinPumpEnable, errors.New("line gone"))
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatal(err)
	}
	err = a.EnterFullVentState()
	if err == nil {
		t.Fatal("vent succeeded despite enable write failure")
	}
	// It must fail because the enable write failed, not because pin 18 is
	// unclaimed — that was the old failure mode and it would mask this one.
	if strings.Contains(err.Error(), "pin 18") {
		t.Fatalf("vent failed on pin 18 rather than the enable error: %v", err)
	}
	if !strings.Contains(err.Error(), "line gone") {
		t.Fatalf("vent error does not mention the injected enable failure: %v", err)
	}
}

func TestVentWithNoPumpChannelStillSucceeds(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c) // no PWM channel, as estop may run
	if err != nil {
		t.Fatal(err)
	}
	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("vent with no pump channel: %v", err)
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Fatal("enable not Low after vent")
	}
}

// A failed enable write leaves the pump off, and PumpDuty must say so.
//
// The error path zeroes the hardware duty but used to leave a.duty at its
// previous value, so PumpDuty() went on reporting an amplitude that was no
// longer applied — a figure the session's duty tracking consumes.
func TestPumpDutyReportsZeroAfterAFailedEnable(t *testing.T) {
	c := gpio.NewFakeChip()
	p := gpio.NewFakePWM()
	a, err := actuator.NewWithPump(c, p)
	if err != nil {
		t.Fatalf("NewWithPump: %v", err)
	}
	defer a.Close()

	if err := a.SetPumpDuty(0.7); err != nil {
		t.Fatalf("SetPumpDuty(0.7): %v", err)
	}
	if got := a.PumpDuty(); got != 0.7 {
		t.Fatalf("PumpDuty = %v, want 0.7", got)
	}

	boom := errors.New("enable line fault")
	c.SetWriteError(actuator.PinPumpEnable, boom)

	if err := a.SetPumpDuty(0.4); err == nil {
		t.Fatal("SetPumpDuty = nil, want the enable write error")
	} else if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want it to wrap %v", err, boom)
	}

	if got := p.Duty(); got != 0 {
		t.Errorf("hardware duty = %v, want 0 after a failed enable", got)
	}
	if got := a.PumpDuty(); got != 0 {
		t.Errorf("PumpDuty = %v, want 0: it reports an amplitude that is not applied", got)
	}
}
