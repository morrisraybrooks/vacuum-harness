// Package actuator drives the vacuum controller's output pins and implements
// the spec 5.5 full-vent safe state.
//
// Ported from /home/morris/apps/src/hardware/ActuatorControl.{h,cpp} and
// HardwareManager::enterFullVentState. Two things in that sequence are part of
// the safety contract, not incidental detail:
//
//   - Vent valves are opened before vacuum feeds are closed, so the chambers
//     are never sealed at pressure even briefly. This matches the C++.
//   - Electrical stimulation is cut before anything pneumatic happens. This is
//     a deliberate change, not a port: HardwareManager::enterFullVentState
//     calls the pneumatics first and the TENS controller second. Cutting the
//     electrical channels first is strictly safer and costs nothing. Do not
//     "restore fidelity" here without a reason.
//
// A write that fails does not abandon the rest of the sequence, and the whole
// sequence is retried a few times before it gives up. Half a vent is worse
// than a reported error, and a transient driver fault must not turn into a
// permanently sealed chamber.
package actuator

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/hardware/gpio"
)

// Vent retry policy. The sequence is a handful of GPIO writes, so a retry
// costs microseconds; a transient driver fault that is not retried costs a
// chamber sealed at pressure.
const (
	ventAttempts = 3
	ventRetryGap = 5 * time.Millisecond
)

// Output pin assignments, BCM numbering, from ActuatorControl.h lines 133-142
// and HardwareManager.h lines 217-248.
const (
	PinSol1 = 17 // outer chamber (AVL) vacuum valve
	PinSol2 = 27 // outer chamber vent valve
	PinSol3 = 22 // tank vent valve
	PinSol4 = 23 // clitoral cylinder vacuum valve
	PinSol5 = 24 // clitoral cylinder vent valve

	PinPumpEnable = 25 // L293D enable
	// PinPumpPWM is the pump amplitude pin. It is NOT claimed as a GPIO line:
	// it belongs to the PWM peripheral (the Pi's PWM0) and is driven through a
	// gpio.PWMLine instead. libgpiod requests are exclusive, so claiming it
	// here would stop the PWM channel from being opened at all.
	PinPumpPWM = 18 // hardware PWM, pump speed — owned by the PWM peripheral
	// PinPulserPWM is software PWM on the UART RX pin: the serial console must
	// stay disabled on this machine.
	PinPulserPWM = 15

	PinTENSEnable = 5  // TENS master enable
	PinTENSPhase  = 6  // TENS polarity
	PinTENSPWM    = 12 // TENS amplitude, hardware PWM channel 0

	PinUrethralEnable = 19 // urethral master enable
	PinUrethralPhase  = 20 // urethral polarity
	PinUrethralPWM    = 13 // urethral amplitude, hardware PWM channel 1
)

// PumpPWMChip and PumpPWMChannel address PinPumpPWM's hardware PWM channel:
// pin 18 is PWM0 channel 0 on pwmchip0 with dtoverlay=pwm.
//
// They live here, beside the pin constants, rather than in package machine,
// so that cmd/estop can open the channel without importing the agent
// harness. The emergency stop depends on no part of it, by design.
const (
	PumpPWMChip    = 0
	PumpPWMChannel = 0
)

// outputPins is every line this package drives, in a fixed order.
var outputPins = []int{
	PinSol1, PinSol2, PinSol3, PinSol4, PinSol5,
	PinPumpEnable, PinPulserPWM,
	PinTENSEnable, PinTENSPhase, PinTENSPWM,
	PinUrethralEnable, PinUrethralPhase, PinUrethralPWM,
}

// OutputPins returns the lines this package claims.
func OutputPins() []int {
	out := make([]int, len(outputPins))
	copy(out, outputPins)
	return out
}

// Actuator owns every output line on the controller.
type Actuator struct {
	mu     sync.Mutex
	lines  map[int]gpio.OutputLine
	closed bool
	// pump is the amplitude channel for PinPumpPWM, nil when none was
	// supplied. Nil is a working actuator with no pump amplitude: the vent
	// still cuts the pump through PinPumpEnable, which is what guarantees it.
	pump gpio.PWMLine
	duty float64
}

// New claims every output line on chip, each driven Low.
//
// It fails if any line is already claimed: one owner per GPIO line is the
// system's first safety rule, and a second Actuator is exactly the condition
// that rule forbids. On failure every line claimed so far is released.
func New(chip gpio.Chip) (*Actuator, error) { return NewWithPump(chip, nil) }

// NewWithPump is New plus the pump amplitude channel.
//
// pump may be nil, in which case SetPumpDuty errors and the vent cuts the
// pump through PinPumpEnable alone. cmd/estop relies on that: a missing PWM
// channel must never stop the emergency stop from running.
func NewWithPump(chip gpio.Chip, pump gpio.PWMLine) (*Actuator, error) {
	a := &Actuator{lines: make(map[int]gpio.OutputLine, len(outputPins)), pump: pump}
	for _, pin := range outputPins {
		l, err := chip.RequestOutput(pin, gpio.Low)
		if err != nil {
			a.releaseAll()
			return nil, fmt.Errorf("actuator: claim pin %d: %w", pin, err)
		}
		a.lines[pin] = l
	}
	return a, nil
}

// SetPumpDuty sets pump amplitude and carries the L293D enable pin with it.
//
// The ordering is asymmetric on purpose — energize last, de-energize first:
//
//   - Raising (fraction > 0): duty is written FIRST, then enable goes High. A
//     failed duty write therefore leaves enable Low and the pump off, rather
//     than enabling the driver onto whatever duty the channel was left at.
//   - Dropping (fraction == 0): enable goes Low FIRST, then duty is zeroed.
//     Enable-low is the authoritative cut, so it goes first and its error is
//     the one that counts.
//
// This is the only method in this package permitted to drive PinPumpEnable
// High. Nothing else may.
func (a *Actuator) SetPumpDuty(fraction float64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return errors.New("actuator: closed")
	}
	if a.pump == nil {
		return errors.New("actuator: no pump PWM channel; pump amplitude unavailable")
	}
	fraction = gpio.ClampDuty(fraction)

	enable, ok := a.lines[PinPumpEnable]
	if !ok {
		return fmt.Errorf("actuator: pin %d not claimed", PinPumpEnable)
	}

	if fraction == 0 {
		// De-energize first: enable-low is the guarantee.
		var errs []error
		if err := enable.Set(gpio.Low); err != nil {
			errs = append(errs, err)
		}
		if err := a.pump.SetDuty(0); err != nil {
			errs = append(errs, err)
		}
		a.duty = 0
		return errors.Join(errs...)
	}

	// Energize last: duty before enable, so a failed write cannot run the pump.
	if err := a.pump.SetDuty(fraction); err != nil {
		return fmt.Errorf("actuator: set pump duty: %w", err)
	}
	if err := enable.Set(gpio.High); err != nil {
		// Best effort: do not leave a duty standing behind a failed enable.
		// Record the zero too, so PumpDuty() does not keep reporting an
		// amplitude that is no longer applied.
		_ = a.pump.SetDuty(0)
		a.duty = 0
		return fmt.Errorf("actuator: raise pump enable: %w", err)
	}
	a.duty = fraction
	return nil
}

// PumpDuty reports the last duty SetPumpDuty successfully applied.
func (a *Actuator) PumpDuty() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.duty
}

// EnterFullVentState drives the machine to the spec 5.5 safe state:
// stimulation off, pulser off, pump off, both chambers vented, tank vented,
// vacuum feeds closed.
//
// Every write is attempted even if an earlier one fails; the joined error
// reports whatever went wrong.
func (a *Actuator) EnterFullVentState() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return errors.New("actuator: closed")
	}

	var err error
	for attempt := 1; attempt <= ventAttempts; attempt++ {
		if err = a.ventOnce(); err == nil {
			return nil
		}
		if attempt < ventAttempts {
			time.Sleep(ventRetryGap)
		}
	}
	return fmt.Errorf("actuator: full vent failed after %d attempts: %w", ventAttempts, err)
}

// ventOnce runs the sequence once. Every write is attempted even if an earlier
// one fails.
func (a *Actuator) ventOnce() error {
	var errs []error
	set := func(pin int, l gpio.Level) {
		line, ok := a.lines[pin]
		if !ok {
			errs = append(errs, fmt.Errorf("actuator: pin %d not claimed", pin))
			return
		}
		if err := line.Set(l); err != nil {
			errs = append(errs, err)
		}
	}

	// 1. Electrical stimulation off first (TENSController::emergencyStop).
	set(PinTENSEnable, gpio.Low)
	set(PinTENSPWM, gpio.Low)
	set(PinTENSPhase, gpio.Low)
	set(PinUrethralEnable, gpio.Low)
	set(PinUrethralPWM, gpio.Low)
	set(PinUrethralPhase, gpio.Low)

	// 2. Pulser off, then pump off (ActuatorControl::emergencyStop).
	//
	// PinPumpEnable going Low is the authoritative cut: it is a GPIO line this
	// actuator owns exclusively, and with it low the L293D outputs are off
	// whatever duty the PWM peripheral is producing. Its error is in errs and
	// so can fail the vent.
	set(PinPulserPWM, gpio.Low)
	set(PinPumpEnable, gpio.Low)
	// Zeroing duty is belt-and-braces reinforcement AFTER that cut, and its
	// failure is deliberately NOT in errs: an unreachable sysfs file must not
	// report a failed vent when the enable line went low correctly.
	if a.pump != nil {
		if err := a.pump.SetDuty(0); err != nil {
			log.Printf("actuator: vent could not zero pump duty (enable is already low, pump is off): %v", err)
		}
	}
	a.duty = 0

	// 3. Open every vent before closing any feed.
	set(PinSol2, gpio.High) // outer chamber vent
	set(PinSol3, gpio.High) // tank vent
	set(PinSol5, gpio.High) // clitoral cylinder vent

	// 4. Close the vacuum feeds.
	set(PinSol1, gpio.Low) // outer chamber vacuum
	set(PinSol4, gpio.Low) // clitoral cylinder vacuum

	return errors.Join(errs...)
}

// SetOuterVacuumValve opens or closes SOL1, the outer chamber (AVL) vacuum
// feed. High is open, matching the vent sequence.
//
// Added for the anti-detachment monitor, which is the only caller that needs
// one valve at a time; everything else drives the whole machine through
// SetPumpDuty or EnterFullVentState.
func (a *Actuator) SetOuterVacuumValve(open bool) error {
	return a.setValve(PinSol1, open, "outer chamber vacuum")
}

// SetOuterVentValve opens or closes SOL2, the outer chamber vent. High is open.
//
// CLOSING THIS REMOVES THE ESCAPE PATH for the outer chamber. The
// anti-detachment monitor closes it deliberately, as the C++ reference does,
// and reopens it the moment the correction is released or any emergency stop
// is raised. EnterFullVentState always reopens it, and nothing here may
// prevent that: a caller holding this closed against a vent is a bug in the
// caller, which is why AntiDetachmentMonitor stands itself down on a stop
// rather than trusting the ordering.
func (a *Actuator) SetOuterVentValve(open bool) error {
	return a.setValve(PinSol2, open, "outer chamber vent")
}

// SetInnerVacuumValve opens or closes SOL4, the clitoral cylinder vacuum
// feed. High is open, matching the vent sequence.
//
// SOL4 and SOL5 have been in the pin map since the port with nothing able to
// open them: the insert, which is the half of the cup that stimulates, was
// unreachable from software. These are its one-valve-at-a-time surface, the
// same shape the shell already had, for the zone regulator in the dual-zone
// design.
func (a *Actuator) SetInnerVacuumValve(open bool) error {
	return a.setValve(PinSol4, open, "clitoral cylinder vacuum")
}

// SetInnerVentValve opens or closes SOL5, the clitoral cylinder vent. High is
// open.
//
// CLOSING THIS REMOVES THE ESCAPE PATH for the insert, exactly as closing
// SOL2 does for the shell. A zone regulator closes it to hold a pressure and
// must reopen it when it stands down. EnterFullVentState always reopens it
// and nothing here may prevent that: a caller holding this shut against a
// vent is a bug in the caller.
//
// Never hold this closed with SOL4 open and unattended. That is the one
// combination that fills a chamber with no way out.
func (a *Actuator) SetInnerVentValve(open bool) error {
	return a.setValve(PinSol5, open, "clitoral cylinder vent")
}

func (a *Actuator) setValve(pin int, open bool, what string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return errors.New("actuator: closed")
	}
	line, ok := a.lines[pin]
	if !ok {
		return fmt.Errorf("actuator: %s pin %d not claimed", what, pin)
	}
	level := gpio.Low
	if open {
		level = gpio.High
	}
	if err := line.Set(level); err != nil {
		return fmt.Errorf("actuator: set %s: %w", what, err)
	}
	return nil
}

// Close releases every line.
func (a *Actuator) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	a.closed = true
	return a.releaseAll()
}

func (a *Actuator) releaseAll() error {
	var errs []error
	for pin, l := range a.lines {
		if err := l.Close(); err != nil {
			errs = append(errs, fmt.Errorf("actuator: release pin %d: %w", pin, err))
		}
		delete(a.lines, pin)
	}
	return errors.Join(errs...)
}
