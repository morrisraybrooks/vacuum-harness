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
	PinPumpPWM    = 18 // hardware PWM, pump speed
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

// outputPins is every line this package drives, in a fixed order.
var outputPins = []int{
	PinSol1, PinSol2, PinSol3, PinSol4, PinSol5,
	PinPumpEnable, PinPumpPWM, PinPulserPWM,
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
}

// New claims every output line on chip, each driven Low.
//
// It fails if any line is already claimed: one owner per GPIO line is the
// system's first safety rule, and a second Actuator is exactly the condition
// that rule forbids. On failure every line claimed so far is released.
func New(chip gpio.Chip) (*Actuator, error) {
	a := &Actuator{lines: make(map[int]gpio.OutputLine, len(outputPins))}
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
	set(PinPulserPWM, gpio.Low)
	set(PinPumpEnable, gpio.Low)
	set(PinPumpPWM, gpio.Low)

	// 3. Open every vent before closing any feed.
	set(PinSol2, gpio.High) // outer chamber vent
	set(PinSol3, gpio.High) // tank vent
	set(PinSol5, gpio.High) // clitoral cylinder vent

	// 4. Close the vacuum feeds.
	set(PinSol1, gpio.Low) // outer chamber vacuum
	set(PinSol4, gpio.Low) // clitoral cylinder vacuum

	return errors.Join(errs...)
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
