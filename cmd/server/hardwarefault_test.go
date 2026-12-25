package main

import (
	"errors"
	"testing"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
	"github.com/morris/vacuum-agents/safety/limits"
)

type flakyReader struct{ fail bool }

func (f *flakyReader) ReadPressure(ch int) (float64, error) {
	if f.fail {
		return 0, errors.New("no answer from the ADC")
	}
	return 40, nil
}
func (f *flakyReader) ReadRaw(ch int) (uint16, error) { return 0, nil }
func (f *flakyReader) Close() error                   { return nil }

// A SENSOR THAT WILL NOT ANSWER IS A HARDWARE FAULT, and it is the one real
// fault source this machine has. Until now checkHardwareFault had no source
// at all and reported "no fault" forever.
func TestConsecutiveReadFailuresBecomeAHardwareFault(t *testing.T) {
	r := &flakyReader{}
	fault := hardwareFaultSource(r)

	// Healthy reads: no fault, however many.
	for i := 0; i < 10; i++ {
		if faulted, _ := fault(); faulted {
			t.Fatalf("a healthy reader reported a fault on read %d", i+1)
		}
	}

	// One failure is not a fault: a single dropped sample is noise.
	r.fail = true
	if faulted, _ := fault(); faulted {
		t.Error("one failed read was reported as a hardware fault")
	}

	// Sustained failure is.
	var faulted bool
	var why string
	for i := 0; i < limits.MaxConsecutiveErrors+2; i++ {
		faulted, why = fault()
	}
	if !faulted {
		t.Fatal("sustained read failure was never reported as a hardware fault")
	}
	if why == "" {
		t.Error("the fault carries no description")
	}
}

// AND IT MUST CLEAR. A machine that recovers must not stay latched faulty,
// or the first dropped sample of a session ends every session after it.
func TestAHardwareFaultClearsWhenReadsRecover(t *testing.T) {
	r := &flakyReader{fail: true}
	fault := hardwareFaultSource(r)

	for i := 0; i < limits.MaxConsecutiveErrors+2; i++ {
		fault()
	}
	if faulted, _ := fault(); !faulted {
		t.Fatal("precondition: it should be faulted by now")
	}

	r.fail = false
	if faulted, why := fault(); faulted {
		t.Errorf("the fault did not clear on a good read: %q", why)
	}
}

// THE WIRING ITSELF, not just the pieces. SetHardwareFaultCallback existing
// and nothing calling it is precisely the defect being fixed here — the same
// shape as SetHardwareCallbacks before wireGuardian existed.
func TestWireGuardianWiresTheFaultSource(t *testing.T) {
	g := readyServerGuardian(t)
	if g.HardwareFaultMonitored() {
		t.Fatal("precondition: nothing wired yet")
	}

	wireGuardian(g, adc.NewFakeReader(), &fakeVent{}, newIntensityLevel())

	if !g.HardwareFaultMonitored() {
		t.Error("wireGuardian left the guardian with no hardware-fault source")
	}
}

func readyServerGuardian(t *testing.T) *safety.SafetyGuardianAgent {
	t.Helper()
	g := safety.NewSafetyGuardianAgent()
	if err := g.Initialize(core.DefaultAgentConfig(g.GetID(), g.GetName(), g.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return g
}
