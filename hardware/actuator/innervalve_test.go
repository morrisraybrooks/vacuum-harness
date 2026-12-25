package actuator_test

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

// SLICE 1 OF THE DUAL-ZONE DESIGN.
//
// SOL4 and SOL5 have been named in the pin map since the port and nothing
// could open them. The insert — the half of the cup that actually stimulates
// — was unreachable from software. These give it the same one-valve-at-a-time
// surface the shell already has.
func TestInnerValvesDriveSol4AndSol5(t *testing.T) {
	a, fake := newActuator(t)

	if err := a.SetInnerVacuumValve(true); err != nil {
		t.Fatalf("SetInnerVacuumValve(true): %v", err)
	}
	if got := fake.State(actuator.PinSol4); got != gpio.High {
		t.Errorf("SOL4 = %v, want High (open)", got)
	}

	if err := a.SetInnerVentValve(true); err != nil {
		t.Fatalf("SetInnerVentValve(true): %v", err)
	}
	if got := fake.State(actuator.PinSol5); got != gpio.High {
		t.Errorf("SOL5 = %v, want High (open)", got)
	}

	if err := a.SetInnerVacuumValve(false); err != nil {
		t.Fatalf("SetInnerVacuumValve(false): %v", err)
	}
	if got := fake.State(actuator.PinSol4); got != gpio.Low {
		t.Errorf("SOL4 = %v, want Low (closed)", got)
	}
}

// THE VENT SEQUENCE STILL WINS. Slice 1 adds a way to CLOSE the insert's
// escape path, which is exactly the thing a safe state has to undo. A caller
// holding the inner vent shut must not survive EnterFullVentState.
func TestFullVentReopensTheInnerVentWhateverTheCallerDid(t *testing.T) {
	a, fake := newActuator(t)

	if err := a.SetInnerVentValve(false); err != nil {
		t.Fatalf("closing inner vent: %v", err)
	}
	if err := a.SetInnerVacuumValve(true); err != nil {
		t.Fatalf("opening inner vacuum: %v", err)
	}

	if err := a.EnterFullVentState(); err != nil {
		t.Fatalf("EnterFullVentState: %v", err)
	}

	if got := fake.State(actuator.PinSol5); got != gpio.High {
		t.Errorf("inner vent SOL5 = %v after full vent, want High (open)", got)
	}
	if got := fake.State(actuator.PinSol4); got != gpio.Low {
		t.Errorf("inner feed SOL4 = %v after full vent, want Low (closed)", got)
	}
}
