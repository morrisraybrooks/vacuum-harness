// Package estop is the vacuum controller's emergency stop.
//
// It is deliberately small and deliberately alone: no web server, no database,
// no agents. Its one job is to notice a reason to stop and drive the machine to
// the spec 5.5 safe state, then stay there until a person explicitly clears it.
//
// Ported from /home/morris/apps/src/safety/EmergencyStop.{h,cpp}.
package estop

import (
	"errors"
	"sync"
	"time"
)

// Safer is whatever can put the machine in its safe state. In production this
// is *actuator.Actuator.
type Safer interface {
	EnterFullVentState() error
}

// Reason is why the emergency stop fired.
type Reason string

const (
	// ReasonButton is the physical emergency stop button on GPIO 21.
	ReasonButton Reason = "hardware_button"
	// ReasonOverPressure is the 80 mmHg trip.
	ReasonOverPressure Reason = "over_pressure"
	// ReasonSensorFault is a sensor that stopped answering, or answered with
	// something that cannot be a pressure.
	ReasonSensorFault Reason = "sensor_fault"
	// ReasonShutdown is an orderly process shutdown, which still vents.
	ReasonShutdown Reason = "shutdown"
)

// ErrNotLatched is returned by Reset when there is nothing to reset.
var ErrNotLatched = errors.New("estop: not latched")

// Latch holds the emergency stop state.
//
// Once triggered it stays latched until Reset succeeds, and the reason it
// reports is always the first cause, not the most recent symptom.
type Latch struct {
	mu       sync.Mutex
	safer    Safer
	latched  bool
	reason   Reason
	detail   string
	at       time.Time
	onTrig   func(Reason, string)
	triggers int

	// ventFailed records that the last attempt to reach the safe state did
	// not succeed. While it is set the machine has not been shown to be safe,
	// so a further trigger re-attempts the vent instead of being swallowed by
	// idempotence, and a reset is refused outright.
	ventFailed bool
	// generation increments on every trigger. Reset uses it to notice that a
	// fresh trip arrived while its condition check was running.
	generation uint64
	// resetting guards against two concurrent resets interleaving.
	resetting bool
}

// NewLatch returns an unlatched Latch that will drive s when triggered.
func NewLatch(s Safer) *Latch {
	return &Latch{safer: s}
}

// OnTrigger registers a callback invoked once per latching trigger, for
// logging. It is called while the latch is held, so it must not block or call
// back into the Latch.
func (l *Latch) OnTrigger(fn func(Reason, string)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onTrig = fn
}

// Trigger drives the machine to the safe state and latches.
//
// While latched AND the machine is confirmed vented, further calls do nothing
// and return nil. If the previous vent FAILED, a further call re-attempts it:
// the machine has not been shown to be safe, and giving up after one failed
// attempt would make a half-vented chamber a quiet terminal state.
//
// If entering the safe state fails, the error is returned and the latch still
// latches — a vent that did not work is more reason to stay stopped.
func (l *Latch) Trigger(r Reason, detail string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.latched && !l.ventFailed {
		// The vent is not re-run, but the trip still happened: record it so a
		// reset whose condition check is in flight notices and refuses.
		l.generation++
		return nil
	}

	first := !l.latched
	// Latch before venting, so a panic or error in the actuator cannot leave
	// the system believing it is running normally.
	l.latched = true
	l.generation++
	if first {
		// The first cause is the one worth reporting; a retry keeps it.
		l.reason = r
		l.detail = detail
		l.at = time.Now()
	}
	l.triggers++

	var err error
	if l.safer != nil {
		err = l.safer.EnterFullVentState()
	}
	l.ventFailed = err != nil

	if first && l.onTrig != nil {
		l.onTrig(r, detail)
	}
	return err
}

// VentFailed reports whether the most recent attempt to reach the safe state
// failed. While true, the machine has not been shown to be safe.
func (l *Latch) VentFailed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ventFailed
}

// RetryVent re-attempts the safe state while a previous attempt is outstanding.
// It is a no-op when the machine is already confirmed vented.
func (l *Latch) RetryVent() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.latched || !l.ventFailed || l.safer == nil {
		return nil
	}
	err := l.safer.EnterFullVentState()
	l.ventFailed = err != nil
	return err
}

// Latched reports whether the emergency stop is currently latched.
func (l *Latch) Latched() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.latched
}

// Reason returns the first cause of the current latch, its detail, and when it
// fired. The zero values are returned when not latched.
func (l *Latch) Reason() (Reason, string, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.reason, l.detail, l.at
}

// Triggers returns how many times the latch has fired since process start.
func (l *Latch) Triggers() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.triggers
}

// ErrResetInProgress is returned when a reset is already running.
var ErrResetInProgress = errors.New("estop: a reset is already in progress")

// ErrVentUnconfirmed is returned when the machine was never confirmed vented.
var ErrVentUnconfirmed = errors.New(
	"estop: the safe state was never confirmed; refusing to reset")

// ErrRetriggered is returned when a fresh trip arrived while the reset's
// condition check was running.
var ErrRetriggered = errors.New(
	"estop: tripped again during the reset check; refusing to reset")

// Reset clears the latch if check passes.
//
// check is the caller's safety gate — typically ResetConditions, which refuses
// while the button is still held or the pressure is still above the trip. It
// is not run at all when the latch is not set.
//
// check runs WITHOUT the latch held. It does blocking hardware I/O — a GPIO
// read and an SPI transfer — and holding the latch across that would mean a
// wedged bus silences the emergency button for as long as the stall lasts.
// A trip arriving during the check wins: the reset is refused and the new
// latch stands.
func (l *Latch) Reset(check func() error) error {
	l.mu.Lock()
	if !l.latched {
		l.mu.Unlock()
		return ErrNotLatched
	}
	if l.resetting {
		l.mu.Unlock()
		return ErrResetInProgress
	}
	if l.ventFailed {
		l.mu.Unlock()
		return ErrVentUnconfirmed
	}
	gen := l.generation
	l.resetting = true
	l.mu.Unlock()

	var checkErr error
	if check != nil {
		checkErr = check()
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.resetting = false

	if checkErr != nil {
		return checkErr
	}
	// Something tripped while the check was in flight.
	if l.generation != gen {
		return ErrRetriggered
	}
	if l.ventFailed {
		return ErrVentUnconfirmed
	}

	l.latched = false
	l.reason = ""
	l.detail = ""
	l.at = time.Time{}
	return nil
}
