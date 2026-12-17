package actuator_test

import (
	"errors"
	"testing"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

// C4: a transient write failure must be retried inside the sequence, not
// surfaced as a permanent half-vent.
func TestEnterFullVentStateRetriesTransientFailures(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	defer a.Close()

	c.SetWriteError(actuator.PinSol2, errors.New("transient driver fault"))

	// Clear the fault after the first attempt's SOL2 write.
	go func() {
		for {
			for _, w := range c.Writes() {
				if w.Offset == actuator.PinSol2 {
					c.SetWriteError(actuator.PinSol2, nil)
					return
				}
			}
		}
	}()

	if err := a.EnterFullVentState(); err != nil {
		t.Errorf("EnterFullVentState = %v, want nil once the fault clears on retry", err)
	}
	if c.State(actuator.PinSol2) != gpio.High {
		t.Error("SOL2 vent not open after a successful retry")
	}
}

func TestEnterFullVentStateGivesUpAfterRetries(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := actuator.New(c)
	if err != nil {
		t.Fatalf("actuator.New: %v", err)
	}
	defer a.Close()

	c.SetWriteError(actuator.PinSol2, errors.New("hard fault"))
	if err := a.EnterFullVentState(); err == nil {
		t.Error("EnterFullVentState = nil, want an error when the fault never clears")
	}
	// Every other line must still be in the safe state.
	if c.State(actuator.PinSol3) != gpio.High || c.State(actuator.PinPumpEnable) != gpio.Low {
		t.Error("the rest of the sequence was abandoned")
	}
}
