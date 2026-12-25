package harness

import (
	"sync"
	"time"
)

// Duty tracks how long the pump has actually been drawing.
//
// This is deliberately not wall-clock session length. A three-hour session
// with pauses is a different load from forty minutes of continuous draw, and
// it is the unbroken stretch that matters. Two numbers are kept:
//
//   - Continuous: the current unbroken run. Returning to zero resets it.
//   - Total: every second of draw this session, rests excluded.
//
// Duty reports. It does not enforce a limit, because no limit has been
// agreed: the number that should stop a session is the user's to set, not
// one invented here. The Monitor is given both figures each turn so it can
// act on them, and they are exposed in Progress.
type Duty struct {
	mu sync.Mutex

	level   float64   // current commanded level, 0 when resting
	since   time.Time // when the current unbroken run began
	running bool

	// until is when the current draw is known to end. A held level has no
	// end, so it is the zero time; a pulse sets it to the end of the burst.
	// A run stays open past a pulse's end for restGap, so that back-to-back
	// pulses chain into one continuous run instead of reading as nothing.
	until time.Time

	// committed marks a run made of pulses, whose draw is already added to
	// total at the moment the pulse is issued. A pulse is a commitment: the
	// machine will draw for that long, so the total reflects it immediately
	// rather than trickling in. Total must then not count the run's elapsed
	// time again on top.
	committed bool

	total time.Duration // completed draw, excluding any run still open
	peak  float64       // highest level seen this session
}

// Level records a commanded intensity change at time now.
//
// Changing between two non-zero levels does not break the run: an Operator
// re-sending set_intensity every turn must not hide a long continuous draw.
// Only a return to zero is a rest.
func (d *Duty) Level(now time.Time, level float64) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if level > d.peak {
		d.peak = level
	}

	switch {
	case level > 0 && !d.running:
		d.running, d.since, d.level = true, now, level
		d.until, d.committed = time.Time{}, false
	case level > 0:
		// Still drawing; the run continues. A held level is open-ended, so
		// from here on its elapsed time is what counts.
		d.level, d.until, d.committed = level, time.Time{}, false
	case d.running:
		if !d.committed {
			d.total += d.drawnBy(now)
		}
		d.running, d.level, d.committed = false, 0, false
		d.until = time.Time{}
	}
}

// Pulse records a bounded burst of draw: it runs for d and stops. Counted in
// the total, because a session driven entirely by pulses would otherwise
// report no duty at all.
func (d *Duty) Pulse(now time.Time, level float64, dur time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if level > d.peak {
		d.peak = level
	}
	if level <= 0 || dur <= 0 {
		return
	}
	end := now.Add(dur)
	d.total += dur // committed the moment it is issued

	// A pulse arriving while a run is still open extends it; one arriving
	// after a real rest starts a new run.
	if d.running && !d.expired(now) {
		if end.After(d.until) {
			d.until = end
		}
		return
	}
	if d.running && !d.committed {
		d.total += d.drawnBy(d.lastEnd())
	}
	d.running, d.since, d.until, d.level, d.committed = true, now, end, level, true
}

// restGap is how long after a burst ends the run is still considered open.
// Short, because it only has to bridge the gap between two pulses issued in
// the same turn; anything longer is a real rest. This is a measurement
// parameter, not a safety limit.
const restGap = 3 * time.Second

// expired reports whether the current run has ended: a bounded draw whose
// end, plus the grace, is in the past. A held level never expires.
func (d *Duty) expired(now time.Time) bool {
	return !d.until.IsZero() && now.After(d.until.Add(restGap))
}

// lastEnd is when the current run actually stopped drawing.
func (d *Duty) lastEnd() time.Time {
	if d.until.IsZero() {
		return d.since
	}
	return d.until
}

// drawnBy is how much of the current run had drawn by now, never counting
// past the end of a bounded burst.
func (d *Duty) drawnBy(now time.Time) time.Duration {
	end := now
	if !d.until.IsZero() && d.until.Before(now) {
		end = d.until
	}
	if end.Before(d.since) {
		return 0
	}
	return end.Sub(d.since)
}

// Continuous is the current unbroken run at now, or zero when resting.
func (d *Duty) Continuous(now time.Time) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.running || d.expired(now) {
		return 0
	}
	return d.drawnBy(now)
}

// Total is every second of draw this session, including the open run.
func (d *Duty) Total(now time.Time) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := d.total
	if d.running && !d.committed {
		t += d.drawnBy(now)
	}
	return t
}

// Peak is the highest level commanded this session.
func (d *Duty) Peak() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.peak
}

// CurrentLevel is the level standing right now, or zero when nothing is
// running. For display: the console had no way to show what the machine was
// actually doing.
func (d *Duty) CurrentLevel(now ...time.Time) float64 {
	t := time.Now()
	if len(now) > 0 {
		t = now[0]
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.running || d.expired(t) {
		return 0
	}
	return d.level
}
