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
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/harness"
)

// Compile-time check that ActuatorMachine satisfies the seam.
var _ harness.Machine = (*ActuatorMachine)(nil)

// pulseRestoreHook is a test seam fired between Pulse's vent-generation check
// and its restore write. It is nil in production and exists because that gap
// has no other observable edge.
var pulseRestoreHook func()

// ActuatorMachine drives the real controller over GPIO and hardware PWM.
type ActuatorMachine struct {
	chip gpio.Chip
	act  *actuator.Actuator
	pump gpio.PWMLine

	// reader is the pressure sensor, nil when the machine was opened
	// without one. Set once at open and only read afterwards.
	reader adc.Reader

	// mu guards ventGen. It is never held across the sleep in Pulse, so
	// SafeState can always proceed while a pulse is sleeping; it IS held
	// across Pulse's generation check and restore write, which must be one
	// atomic step (see Pulse).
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
	// Prove the GPIO lines are ours BEFORE touching the PWM channel. sysfs
	// enforces no exclusivity, so opening the channel first would reconfigure
	// a channel cmd/estop owns — and only then discover, at the enable pin,
	// that estop is running and we may not have it.
	act, err := actuator.New(chip)
	if err != nil {
		_ = chip.Close()
		return nil, err
	}
	if err := act.Close(); err != nil {
		_ = chip.Close()
		return nil, err
	}

	// The pwmchip index is not the same on every Pi, so it is discovered (or
	// set explicitly) rather than hardcoded.
	pwmChip, pwmCh, err := gpio.PumpPWMFromEnv(actuator.PumpPWMChannel)
	if err != nil {
		_ = chip.Close()
		return nil, err
	}
	pump, err := gpio.OpenSysfsPWM(pwmChip, pwmCh, gpio.DefaultPWMPeriod)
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

// OpenWithSensor is Open plus the pressure sensor a live session needs to
// supervise itself.
//
// Open keeps its signature and leaves the reader nil, so cmd/estop and every
// other caller are untouched: estop has its own reader and must not be made
// to depend on this one.
func OpenWithSensor(chipPath, spiDevice string, speedHz int) (*ActuatorMachine, adc.Reader, error) {
	m, err := Open(chipPath)
	if err != nil {
		return nil, nil, err
	}
	r, err := adc.OpenSPI(spiDevice, speedHz)
	if err != nil {
		// The GPIO lines are already ours; hand them back rather than
		// leaving a half-open machine behind.
		_ = m.Close()
		return nil, nil, err
	}
	m.reader = r
	return m, r, nil
}

// Reader is the pressure sensor this machine was opened with, nil when it
// was opened without one.
func (m *ActuatorMachine) Reader() adc.Reader { return m.reader }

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

// SetOuterVacuumValve and SetOuterVentValve expose the outer chamber (AVL)
// valves one at a time, for the anti-detachment monitor. Everything else in
// this type drives the whole machine; these two do not, so the caller owns
// putting the vent back. SafeState always reopens it regardless.
func (m *ActuatorMachine) SetOuterVacuumValve(open bool) error {
	return m.act.SetOuterVacuumValve(open)
}

func (m *ActuatorMachine) SetOuterVentValve(open bool) error {
	return m.act.SetOuterVentValve(open)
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

	// The generation check and the restore must be ONE atomic step. Reading
	// the generation, releasing the lock, and only then writing would leave a
	// gap in which a vent completes unseen — and the restore would re-raise
	// enable on a machine that has just been vented, with nothing to vent it
	// again afterwards.
	//
	// Holding m.mu here cannot block a vent for long: SafeState takes m.mu
	// only to bump the counter, so it waits at most one duty write
	// (microseconds), never the sleep above. Either SafeState bumps first and
	// this sees the change, or this restores first and the vent lands after.
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ventGen != gen {
		// A vent happened. It wins — and skipping the restore is not enough:
		// if the vent landed before this pulse's own duty write, the vent's
		// zero was overwritten by that write, so drive duty back to 0 rather
		// than leave this pulse's amplitude standing on a vented machine.
		return m.act.SetPumpDuty(0)
	}
	if pulseRestoreHook != nil {
		pulseRestoreHook()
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
//
// The vent comes first and is not optional: releasing the actuator lines
// hands back the enable pin, and handing it back while it is High with a
// duty standing would leave the pump running with no owner. The PWM channel
// is closed before the GPIO lines for the same reason — sysfs state outlives
// the process, GPIO claims do not.
func (m *ActuatorMachine) Close() error {
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if m.act != nil {
		keep(m.SafeState())
	}
	if m.pump != nil {
		keep(m.pump.Close())
	}
	if m.reader != nil {
		// The machine opened the SPI node, so the machine hands it back.
		keep(m.reader.Close())
	}
	if m.act != nil {
		keep(m.act.Close())
	}
	if m.chip != nil {
		keep(m.chip.Close())
	}
	return first
}
