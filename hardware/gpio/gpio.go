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
