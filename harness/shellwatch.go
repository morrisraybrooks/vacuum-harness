package harness

import (
	"sync"
	"time"
)

// OperatorSilenceDeadline is how long the Operator may go without speaking
// before the shell returns to the monitor. NOT BENCH CALIBRATED.
//
// WHY A DEADLINE EXISTS AT ALL. The Operator now drives the shell, and its
// setpoint stays latched between turns — which is correct, because the grip
// must not drop while a model composes a sentence. The consequence is that a
// HUNG model's last setpoint is indistinguishable from a healthy one: the
// machine keeps holding whatever it was last told, and nothing reports a
// failure, because from the valve's point of view nothing failed. Without a
// deadline the backstop can never fire, since it is waiting for a signal
// that a hang does not produce.
//
// 90 seconds: Mistral turns in this harness have run 30-60s on a slow turn,
// so this clears a slow turn without letting a hung agent own the grip for
// minutes. TestTheDeadlineClearsASlowModelTurn guards the lower bound.
const OperatorSilenceDeadline = 90 * time.Second

// MonitorHoldMmHg is the shell pressure the monitor holds when it has the
// shell. NOT BENCH CALIBRATED: mid-band, chosen to be obviously inside the
// grip range rather than at either edge of it.
const MonitorHoldMmHg = 35.0

// ShellWatch tracks who is holding the shell: the Operator, the monitor as
// a backstop, or nobody because the session is over.
//
// It answers one question — whose setpoint should the shell follow right
// now — and deliberately does not act on the answer. Driving valves belongs
// to the loop that owns the hardware.
type ShellWatch struct {
	mu        sync.Mutex
	lastSpoke time.Time
	spoken    bool
	ended     bool
}

// NewShellWatch returns a watch in which the MONITOR holds the shell.
//
// The Operator has not spoken yet, so it cannot be holding anything. On real
// hardware this is the planning stage, and before that the cup is in a hand
// with nothing to grip.
func NewShellWatch(now time.Time) *ShellWatch {
	return &ShellWatch{lastSpoke: now}
}

// OperatorSpoke records a turn landing, which takes or keeps the shell.
func (w *ShellWatch) OperatorSpoke(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.spoken = true
	w.lastSpoke = now
}

// SessionEnded latches the watch off. It never un-latches.
func (w *ShellWatch) SessionEnded() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ended = true
}

// Holder reports "operator", "monitor" or "ended".
//
// ENDED IS CHECKED FIRST, and that ordering is the safety property. A
// deadline that fires 80 seconds after a session stopped would otherwise
// hand the shell to a monitor that would then drive valves on a machine
// nobody is using — and on a session that ended with a safeword, re-grip a
// cup the user stopped to take off.
func (w *ShellWatch) Holder(now time.Time) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ended {
		return "ended"
	}
	if !w.spoken {
		return "monitor"
	}
	if now.Sub(w.lastSpoke) >= OperatorSilenceDeadline {
		return "monitor"
	}
	return "operator"
}
