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
// It is idempotent: while latched, further calls do nothing and return nil.
// If entering the safe state fails, the error is returned and the latch still
// latches — a vent that did not work is more reason to stay stopped.
func (l *Latch) Trigger(r Reason, detail string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.latched {
		return nil
	}

	// Latch before venting, so a panic or error in the actuator cannot leave
	// the system believing it is running normally.
	l.latched = true
	l.reason = r
	l.detail = detail
	l.at = time.Now()
	l.triggers++

	var err error
	if l.safer != nil {
		err = l.safer.EnterFullVentState()
	}
	if l.onTrig != nil {
		l.onTrig(r, detail)
	}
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

// Reset clears the latch if check passes.
//
// check is the caller's safety gate — typically ResetConditions, which refuses
// while the button is still held or the pressure is still above the trip. It
// is not run at all when the latch is not set.
func (l *Latch) Reset(check func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.latched {
		return ErrNotLatched
	}
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	l.latched = false
	l.reason = ""
	l.detail = ""
	l.at = time.Time{}
	return nil
}
