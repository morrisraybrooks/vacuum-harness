package estop

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

// PinButton is the emergency stop button, BCM numbering.
// (EmergencyStop.h line 91: GPIO 21, input, active-low, pull-up.)
const PinButton = 21

// DefaultButtonPoll is how often the button line is sampled. The C++ used a
// 20 ms timer; the critical-phase response budget is 25 ms, so sampling slower
// than this would spend the whole budget in the poll interval alone.
const DefaultButtonPoll = 20 * time.Millisecond

// ButtonWatcher polls the emergency stop button and trips a Latch on a press.
//
// A read error is never recorded as "not pressed". Doing so would mean a press
// that began during the error shows no rising edge on the next good read, and
// is lost. Instead the last known state is kept and the error is counted; once
// MaxConsecutiveErrors reads in a row have failed, a button we cannot read is
// itself a reason to stop.
type ButtonWatcher struct {
	line  gpio.InputLine
	latch *Latch
	poll  time.Duration

	mu        sync.Mutex
	lastState bool
	errCount  int
}

// NewButtonWatcher returns a watcher polling line every poll interval.
// A non-positive poll uses DefaultButtonPoll.
func NewButtonWatcher(line gpio.InputLine, l *Latch, poll time.Duration) *ButtonWatcher {
	if poll <= 0 {
		poll = DefaultButtonPoll
	}
	return &ButtonWatcher{line: line, latch: l, poll: poll}
}

// Errors returns the number of consecutive failed reads.
func (w *ButtonWatcher) Errors() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.errCount
}

// Run polls until ctx is done. It returns nil on cancellation.
func (w *ButtonWatcher) Run(ctx context.Context) error {
	t := time.NewTicker(w.poll)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			w.step()
		}
	}
}

// step samples the button once.
func (w *ButtonWatcher) step() {
	active, err := w.line.Active()

	w.mu.Lock()
	if err != nil {
		w.errCount++
		count := w.errCount
		w.mu.Unlock()
		// Deliberately leave lastState untouched: see the type comment.
		if count >= limits.MaxConsecutiveErrors {
			_ = w.latch.Trigger(ReasonSensorFault,
				fmt.Sprintf("emergency button unreadable: %d consecutive errors: %v", count, err))
		}
		return
	}

	w.errCount = 0
	rising := active && !w.lastState
	w.lastState = active
	w.mu.Unlock()

	if rising {
		_ = w.latch.Trigger(ReasonButton, "hardware emergency button pressed")
	}
}
