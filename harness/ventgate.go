package harness

import (
	"sync"
	"time"
)

// InsertZeroHold is how long the insert must read zero, continuously, before
// the shell may be vented.
//
// A HOLD, NOT A SAMPLE. Morris specified "zero for a second" and the word
// that matters is continuous: one noisy reading at zero must not unlatch the
// vent on a cup that is still engaged. A 10-bit ADC on a 0-78.8 mmHg range
// is about 0.077 mmHg per count, so a reading sitting near zero will cross
// it repeatedly, and an implementation that accumulated across those
// crossings would open the gate while the insert was still holding.
const InsertZeroHold = 1 * time.Second

// insertZeroMmHg is the reading at or below which the insert counts as
// vented. NOT BENCH CALIBRATED.
//
// It is not 0.0 because a real sensor at atmosphere does not read 0.0: with
// Offset -3.33 and Slope 16.67 the quiet reading wanders by a count or two
// either side. A gate that demanded exact zero would never open, which on
// this path means a cup that can never be taken off.
const insertZeroMmHg = 0.5

// VentGate decides whether the shell may be vented yet.
//
// WHY THE SHELL VENT IS GATED AT ALL. The corona insert has a deliberate
// undercut — corona 38 mm against a 27 mm collar, 4 mm of overhang per side
// — so under vacuum it is hooked into tissue. Venting the shell first takes
// away the grip that holds the cup steady while the insert is still hooked
// on, which is the entrapment case the cup doc warns about in capitals. The
// insert comes off first. Always.
type VentGate struct {
	mu        sync.Mutex
	zero      bool      // is the insert currently at or below insertZeroMmHg
	zeroSince time.Time // when the current run of zero readings began
}

// NewVentGate returns a gate that is CLOSED. An unsampled gate must never
// read as open: the zero value of a safety interlock is "not yet".
func NewVentGate() *VentGate { return &VentGate{} }

// Sample records an insert reading. A reading above the threshold clears the
// run; a reading at or below it starts one, or lets a running one continue.
func (g *VentGate) Sample(now time.Time, insertMmHg float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if insertMmHg > insertZeroMmHg {
		g.zero = false
		g.zeroSince = time.Time{}
		return
	}
	if !g.zero {
		g.zero = true
		g.zeroSince = now
	}
}

// MayVentShell reports whether the insert has been at zero for the full
// hold. It never opens on its own: something must have sampled it.
func (g *VentGate) MayVentShell(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.zero {
		return false
	}
	return now.Sub(g.zeroSince) >= InsertZeroHold
}
