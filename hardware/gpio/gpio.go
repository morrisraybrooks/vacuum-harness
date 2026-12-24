// Package gpio wraps GPIO line access behind interfaces small enough to fake.
//
// The vacuum controller's first safety rule is that a GPIO line has exactly one
// owner: libgpiod v2 line requests are exclusive, and two processes or two
// objects believing they drive the pump is worse than either alone. The Chip
// interface hands out a line once; asking twice is an error, in the fake as on
// the hardware.
package gpio

// Level is a logical line level. For an active-low input the logical level and
// the electrical level differ; Active() reports the logical one.
type Level bool

const (
	// High drives the line to its active level.
	High Level = true
	// Low drives the line to its inactive level.
	Low Level = false
)

// String renders a Level for test failures and logs.
func (l Level) String() string {
	if l {
		return "High"
	}
	return "Low"
}

// Chip is a GPIO character device that hands out exclusive line requests.
type Chip interface {
	// RequestOutput claims offset as an output, driven to initial immediately.
	RequestOutput(offset int, initial Level) (OutputLine, error)
	// RequestInputActiveLowPullUp claims offset as an input with a pull-up bias
	// and active-low polarity: the wiring the emergency stop button uses.
	RequestInputActiveLowPullUp(offset int) (InputLine, error)
	// Close releases the chip. Lines should be closed first.
	Close() error
}

// OutputLine is a claimed output line.
type OutputLine interface {
	// Set drives the line. It returns an error if the line is closed or the
	// write fails; callers driving a safe state must keep going after an error
	// rather than abandoning the remaining lines.
	Set(Level) error
	// Close releases the line back to the chip.
	Close() error
}

// InputLine is a claimed input line.
//
// Implementations must be safe for concurrent use: the button watcher polls one
// while the reset handler reads the same line on demand.
type InputLine interface {
	// Active reports whether the line is at its logical active level. An error
	// means the read failed and the boolean is meaningless — in particular it
	// must not be recorded as "not pressed".
	Active() (bool, error)
	// Close releases the line back to the chip.
	Close() error
}

// PWMLine is a claimed PWM channel, driven by duty cycle rather than level.
//
// A PWM channel is not a GPIO line and is never handed out by Chip: the
// pump's amplitude pin belongs to the PWM peripheral, not to the GPIO
// character device, and the two cannot both own it.
//
// Duty is a fraction of the channel's period, 0..1. Implementations clamp
// out-of-range values rather than erroring, so a stray level from an agent
// cannot fail a write, but they must treat NaN as 0 — the safe end.
type PWMLine interface {
	// SetDuty drives the channel to fraction of its period, clamped to 0..1.
	SetDuty(fraction float64) error
	// Duty reports the last duty successfully written.
	Duty() float64
	// Close drives the duty to 0 and releases the channel.
	Close() error
}

// ClampDuty constrains a duty fraction to 0..1, mapping NaN to 0.
//
// NaN compares false against both bounds, so a plain min/max pair lets it
// through; on this hardware that would reach a pump, which is why it is a
// named function with its own test rather than two inline comparisons.
func ClampDuty(fraction float64) float64 {
	if fraction != fraction { // NaN
		return 0
	}
	if fraction < 0 {
		return 0
	}
	if fraction > 1 {
		return 1
	}
	return fraction
}
