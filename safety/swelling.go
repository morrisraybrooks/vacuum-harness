package safety

import (
	"sync"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// swellingDeadbandMmHg is how much the insert pressure must climb between
// samples before it counts as rising.
//
// NOT BENCH CALIBRATED. The MCP3008 is 10-bit behind a 16.67 mmHg/V divider,
// so one count is roughly 0.08 mmHg and a still chamber will jitter by a few
// counts. 0.5 sits well above that jitter and well below any real
// engorgement, which the cup doc puts at tens of mmHg over seconds. The
// figure needs a bench session; the DEADBAND does not — without one, noise
// alone would report swelling, and swelling is an excuse for an AVL drop.
const swellingDeadbandMmHg = 0.5

// SwellingWatcher reads the insert's pressure and reports whether it is
// rising, which is what AntiDetachmentMonitor.SetSwellingIndicator wants.
//
// WHY THIS EXISTS. On the shell sensor alone, a person swelling and a cup
// slipping off are the same reading: the AVL falling toward atmosphere. The
// monitor has carried a hook for the second signal since the port, with the
// comment "No sensor sets this either". Channel 2 is that sensor and nothing
// read it.
//
// It is a separate type rather than another method on DetachmentHardware so
// that existing implementations of that interface keep working untouched.
//
// It never reports rising on a failed read. Erring toward "not swelling"
// leaves the monitor free to treat an AVL drop as a seal failure, which is
// the response that keeps the cup on a body. A broken sensor must not
// manufacture an excuse for one that is coming off.
type SwellingWatcher struct {
	reader adc.Reader

	mu       sync.Mutex
	last     float64
	haveLast bool
	rising   bool
}

// NewSwellingWatcher builds a watcher over a pressure reader.
func NewSwellingWatcher(r adc.Reader) *SwellingWatcher {
	return &SwellingWatcher{reader: r}
}

// Sample takes one reading and updates the rising verdict.
//
// The first sample can only establish a baseline: one reading is not a
// direction. It leaves rising false, which is the safe answer.
func (w *SwellingWatcher) Sample() {
	p, err := w.reader.ReadPressure(adc.InnerChannel)

	w.mu.Lock()
	defer w.mu.Unlock()

	if err != nil {
		// Drop the baseline too. Resuming a comparison against a reading from
		// before an outage would compare across an unknown gap.
		w.rising = false
		w.haveLast = false
		return
	}
	if !w.haveLast {
		w.last, w.haveLast, w.rising = p, true, false
		return
	}
	w.rising = p > w.last+swellingDeadbandMmHg
	w.last = p
}

// Rising reports whether the insert pressure climbed on the last sample.
func (w *SwellingWatcher) Rising() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rising
}

// Feed pushes the current verdict into an anti-detachment monitor. This is
// the wiring the monitor's hook has been waiting for.
func (w *SwellingWatcher) Feed(m *AntiDetachmentMonitor) {
	m.SetSwellingIndicator(w.Rising())
}
