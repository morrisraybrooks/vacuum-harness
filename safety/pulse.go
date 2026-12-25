package safety

import (
	"sync"
	"time"

	"github.com/morris/vacuum-agents/safety/limits"
)

// The pulse frequency range, from the cup documentation.
//
// Below the floor the chamber has time to equalise and it stops being a
// pulse. Above the ceiling the solenoid cannot keep up: small valves are
// quoted around 100 ms response, which is already marginal at 13 Hz — a
// half-period there is only 38 ms. Asking for more does not produce a faster
// pulse, it produces whatever the valve manages, which is not a waveform
// anybody designed.
const (
	MinPulseHz = 5.0
	MaxPulseHz = 13.0
)

// PulseGenerator oscillates a zone's target between two pressures.
//
// IT MOVES THE TARGET, NOT THE VALVES. Chopping the valves directly would be
// the obvious way to do this and it would bypass the interlock and the
// ceiling clamp that ZoneRegulator exists to enforce. Riding on the target
// means every pulse still goes through a regulator that will not open both
// valves at once and will not exceed the ceiling, whatever this waveform
// asks for. A bug in here cannot become an unsafe valve state.
//
// WHAT IS NOT KNOWN HERE. The waveform is a square wave between two
// pressures at a frequency, and that is all this can honestly claim. Whether
// the chamber actually REACHES either end of the band in a half-period
// depends on the duty-to-mmHg curve that has not been measured: a 16 cm³
// insert at 13 Hz has 38 ms to move, and nothing at this desk knows whether
// it moves 10 mmHg or 1 in that time.
//
// So this produces a correct COMMAND stream. Whether it produces a pulse a
// person would feel is a bench question, and the honest answer today is that
// nobody has measured it.
type PulseGenerator struct {
	zone *ZoneRegulator

	mu        sync.Mutex
	low, high float64
	hz        float64
	started   bool
	start     time.Time
	stopped   bool
}

// NewPulseGenerator builds a square-wave pulse between low and high at hz.
//
// The band is clamped to the stimulation ceiling and the frequency to the
// range the valves can actually follow. Clamping rather than refusing, for
// the same reason as everywhere else here: a refused call leaves the zone
// doing whatever it was doing, which is worse than doing the nearest safe
// thing.
func NewPulseGenerator(z *ZoneRegulator, low, high, hz float64) *PulseGenerator {
	ceiling := limits.MaxPressureStimulationMmHg
	if high > ceiling {
		high = ceiling
	}
	if low > high {
		low = high
	}
	if low < 0 {
		low = 0
	}
	switch {
	case hz < MinPulseHz:
		hz = MinPulseHz
	case hz > MaxPulseHz:
		hz = MaxPulseHz
	}
	return &PulseGenerator{zone: z, low: low, high: high, hz: hz}
}

// Low, High and Hz report the clamped waveform.
func (p *PulseGenerator) Low() float64  { p.mu.Lock(); defer p.mu.Unlock(); return p.low }
func (p *PulseGenerator) High() float64 { p.mu.Lock(); defer p.mu.Unlock(); return p.high }
func (p *PulseGenerator) Hz() float64   { p.mu.Lock(); defer p.mu.Unlock(); return p.hz }

// TickAt advances the waveform to time now and sets the zone's target.
//
// Time is passed in rather than read so the waveform is a pure function of
// the clock: a test can step it without sleeping, and a caller driving it
// from a 100 Hz loop and one driving it from a timer get the same shape.
func (p *PulseGenerator) TickAt(now time.Time) {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	if !p.started {
		p.start, p.started = now, true
	}
	period := time.Duration(float64(time.Second) / p.hz)
	elapsed := now.Sub(p.start)
	target := p.low
	// First half of each period is the high phase.
	if period > 0 && (elapsed%period) < period/2 {
		target = p.high
	}
	p.mu.Unlock()

	p.zone.SetTarget(target)
}

// Stop ends the pulse and vents the zone.
//
// A pulse that ended on its high phase would otherwise leave the chamber at
// the top of the band with nothing driving it anywhere. Stopping is a
// request to stop, and the resting state of this machine is vented — a zero
// target is what ZoneRegulator treats as vent.
//
// It stays stopped: a stray tick from a loop that has not noticed yet must
// not restart stimulation.
func (p *PulseGenerator) Stop() {
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
	p.zone.SetTarget(0)
}

// Stopped reports whether this generator has been stopped.
func (p *PulseGenerator) Stopped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopped
}
