// Package machine binds the harness hardware seam (harness.Machine) to the
// real GPIO actuator. It is used only when HARDWARE_LIVE is set and a GPIO
// chip is available.
//
// Only SafeState is wired to real hardware today: the actuator package
// exposes the vented/stimulation-off state and nothing else. The stimulation
// methods return harness.ErrNotImplemented until the PWM amplitude-control
// layer exists; they drive no pins, so nothing untested ever energizes.
package machine

import (
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/harness"
)

// Compile-time check that ActuatorMachine satisfies the seam.
var _ harness.Machine = (*ActuatorMachine)(nil)

// ActuatorMachine drives the real controller over GPIO.
type ActuatorMachine struct {
	chip gpio.Chip
	act  *actuator.Actuator
}

// Open claims the GPIO chip and actuator lines. chipPath is typically
// "/dev/gpiochip0" on the Pi. It fails (so the caller can fall back to
// dry-run) when no chip is present, e.g. on a dev laptop.
func Open(chipPath string) (*ActuatorMachine, error) {
	chip, err := gpio.OpenChip(chipPath, "vacuum-chat")
	if err != nil {
		return nil, err
	}
	act, err := actuator.New(chip)
	if err != nil {
		_ = chip.Close()
		return nil, err
	}
	m := &ActuatorMachine{chip: chip, act: act}
	// Start from the known safe state.
	if err := m.act.EnterFullVentState(); err != nil {
		_ = m.Close()
		return nil, err
	}
	return m, nil
}

// SafeState drives the machine to spec's full-vent, stimulation-off state.
// This is the one capability wired to real hardware today.
func (m *ActuatorMachine) SafeState() error { return m.act.EnterFullVentState() }

// SetIntensity is not yet supported on hardware (no PWM amplitude layer).
func (m *ActuatorMachine) SetIntensity(level float64) error { return harness.ErrNotImplemented }

// Pulse is not yet supported on hardware.
func (m *ActuatorMachine) Pulse(intensity float64, d time.Duration) error {
	return harness.ErrNotImplemented
}

// Tens is not yet supported on hardware.
func (m *ActuatorMachine) Tens(intensity float64, d time.Duration) error {
	return harness.ErrNotImplemented
}

// SetPattern is not yet supported on hardware.
func (m *ActuatorMachine) SetPattern(name string) error { return harness.ErrNotImplemented }

// Speak is not hardware on this controller (audio lives elsewhere).
func (m *ActuatorMachine) Speak(text string) error { return harness.ErrNotImplemented }

// Close vents and releases the GPIO lines.
func (m *ActuatorMachine) Close() error {
	var first error
	if m.act != nil {
		if err := m.act.Close(); err != nil {
			first = err
		}
	}
	if m.chip != nil {
		if err := m.chip.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
