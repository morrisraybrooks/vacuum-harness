// Package machine binds the harness hardware seam (harness.Machine) to the
// real GPIO actuator. It is used only when HARDWARE_LIVE is set and a GPIO
// chip is available.
//
// Pump amplitude is real: SetIntensity and Pulse drive a hardware PWM channel
// (the Pi's PWM0 on pin 18) and carry the L293D enable pin with it. TENS,
// urethral stimulation and the dedicated pulser channel are NOT implemented
// and return harness.ErrNotImplemented; they drive no pins, so nothing
// untested ever energizes.
//
// IMPORTANT: the live path has never run on hardware. There is no GPIO chip
// and no PWM peripheral on the development machine, so these bindings are
// exercised only against fakes. The PWM channel additionally requires
// dtoverlay=pwm and is Raspberry Pi only.
package machine

import (
	"sync"
	"time"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/harness"
)

// Compile-time check that ActuatorMachine satisfies the seam.
var _ harness.Machine = (*ActuatorMachine)(nil)

// PumpPWMChip and PumpPWMChannel address the pump's hardware PWM channel.
// Pin 18 is PWM0 channel 0 on pwmchip0 with dtoverlay=pwm.
const (
	PumpPWMChip    = 0
	PumpPWMChannel = 0
)

// ActuatorMachine drives the real controller over GPIO and hardware PWM.
type ActuatorMachine struct {
	chip gpio.Chip
	act  *actuator.Actuator
	pump gpio.PWMLine

	// mu guards ventGen only. It is never held across a sleep or a hardware
	// write, so SafeState can always proceed while a Pulse is sleeping.
	mu sync.Mutex
	// ventGen counts vents. Pulse samples it before sleeping and again
	// afterwards: if it moved, a vent happened and the pre-pulse duty must
	// NOT be restored, or the pulse would re-energize an already-safe machine.
	ventGen uint64
}

// Open claims the GPIO chip, the actuator lines and the pump PWM channel.
// chipPath is typically "/dev/gpiochip0" on the Pi. It fails (so the caller
// can fall back to dry-run) when any of the three is unavailable, e.g. on a
// dev laptop or a Pi without dtoverlay=pwm.
func Open(chipPath string) (*ActuatorMachine, error) {
	chip, err := gpio.OpenChip(chipPath, "vacuum-chat")
	if err != nil {
		return nil, err
	}
	pump, err := gpio.OpenSysfsPWM(PumpPWMChip, PumpPWMChannel, gpio.DefaultPWMPeriod)
	if err != nil {
		_ = chip.Close()
		return nil, err
	}
	m, err := OpenWith(chip, pump)
	if err != nil {
		_ = pump.Close()
		_ = chip.Close()
		return nil, err
	}
	return m, nil
}

// OpenWith builds a machine over an already-claimed chip and PWM channel.
// It exists so the bindings can be tested against fakes.
func OpenWith(chip gpio.Chip, pump gpio.PWMLine) (*ActuatorMachine, error) {
	act, err := actuator.NewWithPump(chip, pump)
	if err != nil {
		return nil, err
	}
	m := &ActuatorMachine{chip: chip, act: act, pump: pump}
	// Start from the known safe state.
	if err := m.SafeState(); err != nil {
		_ = m.Close()
		return nil, err
	}
	return m, nil
}

// SetIntensity drives pump amplitude. Level is 0..1; 0 drops the enable pin.
func (m *ActuatorMachine) SetIntensity(level float64) error {
	return m.act.SetPumpDuty(level)
}

// Pulse holds intensity for d, then restores the previous amplitude.
//
// The sleep holds no lock, so a vent is never queued behind it. If a vent
// lands at any point after this pulse started, the pulse drives duty to 0
// instead of restoring: a safe state must not be undone by a pulse that
// started before it.
//
// Note that a vent cannot interleave inside a duty write — the actuator
// serializes them on its own mutex — so the generation check is only racing
// the few instructions before SetPumpDuty acquires that mutex.
func (m *ActuatorMachine) Pulse(intensity float64, d time.Duration) error {
	prev := m.act.PumpDuty()
	gen := m.ventGeneration()
	if err := m.act.SetPumpDuty(intensity); err != nil {
		return err
	}
	time.Sleep(d)
	if m.ventGeneration() != gen {
		// A vent happened. It wins — and skipping the restore is not enough:
		// if the vent landed between the generation sample above and this
		// pulse's own duty write, the vent's zero was overwritten by that
		// write, so the pulse must actively drive duty back to 0 rather than
		// leave its own amplitude standing on a vented machine.
		return m.act.SetPumpDuty(0)
	}
	return m.act.SetPumpDuty(prev)
}

// Tens is not supported: there is no TENS amplitude layer, by decision.
func (m *ActuatorMachine) Tens(intensity float64, d time.Duration) error {
	return harness.ErrNotImplemented
}

// SetPattern is not supported on this controller.
func (m *ActuatorMachine) SetPattern(name string) error { return harness.ErrNotImplemented }

// Speak is not hardware on this controller (audio lives elsewhere).
func (m *ActuatorMachine) Speak(text string) error { return harness.ErrNotImplemented }

// SafeState drives the machine to spec's full-vent, stimulation-off state.
//
// The vent generation is bumped BEFORE venting, so a Pulse that samples it
// mid-vent still abandons its restore.
func (m *ActuatorMachine) SafeState() error {
	m.mu.Lock()
	m.ventGen++
	m.mu.Unlock()
	return m.act.EnterFullVentState()
}

func (m *ActuatorMachine) ventGeneration() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ventGen
}

// Close vents, then releases the PWM channel and the GPIO lines.
func (m *ActuatorMachine) Close() error {
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if m.act != nil {
		keep(m.act.Close())
	}
	if m.pump != nil {
		keep(m.pump.Close())
	}
	if m.chip != nil {
		keep(m.chip.Close())
	}
	return first
}
