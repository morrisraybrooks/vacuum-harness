package machine

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

// TestVentBetweenGenCheckAndRestoreDoesNotReEnergize covers the window the
// vent-generation check alone leaves open on the FAR side of the sleep: the
// generation is read, and only then is the pre-pulse duty written back. A
// vent completing in that gap is invisible to the check, so the restore
// re-raises enable on a machine that has just been vented — and nothing
// vents again afterwards, so the pump stays running until the next explicit
// SafeState.
//
// pulseRestoreHook is the seam for that gap; it is nil in production.
func TestVentBetweenGenCheckAndRestoreDoesNotReEnergize(t *testing.T) {
	c, p := gpio.NewFakeChip(), gpio.NewFakePWM()
	m, err := OpenWith(c, p)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetIntensity(0.3); err != nil {
		t.Fatal(err)
	}

	vented := make(chan struct{})
	var once bool
	pulseRestoreHook = func() {
		if once {
			return
		}
		once = true
		go func() {
			_ = m.SafeState()
			close(vented)
		}()
		// Give the vent a chance to land in the gap. If the restore is
		// correctly serialized against SafeState this times out, which is the
		// fix working; if it is not, the vent completes and the restore then
		// re-energizes a vented machine.
		select {
		case <-vented:
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Cleanup(func() { pulseRestoreHook = nil })

	if err := m.Pulse(0.9, 20*time.Millisecond); err != nil {
		t.Fatalf("Pulse = %v", err)
	}
	<-vented

	if p.Duty() != 0 {
		t.Errorf("duty = %v after a vent landed between the generation check and the restore, want 0", p.Duty())
	}
	if c.State(actuator.PinPumpEnable) != gpio.High {
		// not an error state; checked below
	}
	if c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Errorf("enable High after a vent landed between the generation check and the restore — the pump is running after a safeword")
	}
}
