package harness

import (
	"fmt"
	"strings"
)

// Mode is one of the four named presets from the cup design.
type Mode string

const (
	ModeHold        Mode = "hold"
	ModeEngorge     Mode = "engorge"
	ModePulse       Mode = "pulse"
	ModeAlternating Mode = "alternating"
)

// The frequency range a pulse may use, restated from safety.MinPulseHz and
// safety.MaxPulseHz so this package does not depend on safety. A test in
// safety/limits fails if they drift.
const (
	MinPulseHzForModes = 5.0
	MaxPulseHzForModes = 13.0
)

// AllModes lists the four, for tests and for an agent-facing listing.
func AllModes() []Mode {
	return []Mode{ModeHold, ModeEngorge, ModePulse, ModeAlternating}
}

// Profile is what a mode means in numbers: a band on the insert, and either
// a frequency (a pulse) or a dwell (an alternation), never both.
//
// NOT BENCH CALIBRATED. Every figure below is a guess resting on
// IntensityToMmHg, which is itself a straight-line guess at an unmeasured
// curve. They are plausible, ordered sensibly, and inside the ceiling; what
// they are not is measured against a body or even against the hardware.
//
// A preset is the most dangerous kind of uncalibrated number, because it
// carries a name that sounds like it was chosen for a reason. "Engorge" will
// be read as a considered setting. It is a guess with a good name.
type Profile struct {
	Mode     Mode
	Low      float64 // mmHg; equal to High for a steady mode
	High     float64 // mmHg
	Hz       float64 // pulse frequency; 0 for steady and for alternating
	DwellSec float64 // seconds held at each end; 0 for steady and for pulse
}

// Steady reports whether this mode holds one pressure rather than moving
// between two.
func (p Profile) Steady() bool { return p.Hz == 0 && p.DwellSec == 0 }

// profiles holds the four presets.
//
// WHY ALTERNATING IS A DWELL AND NOT A FREQUENCY, which is the one thing
// building this slice changed about the design:
//
// PulseGenerator clamps to 5-13 Hz, because below 5 Hz the chamber has time
// to equalise and it stops being a pulse. For Alternating, equalising is the
// entire point — it is meant to fill and release, not to vibrate. Expressed
// as a frequency it would be clamped up to 5 Hz and become a Pulse. So it
// carries DwellSec and drives the zone regulator's target directly, which
// keeps the 5-13 Hz clamp honest for the thing it was written for.
var profiles = map[Mode]Profile{
	// Steady and gentle: a seal with a little draw, meant to be wearable.
	// At the gentle ceiling rather than the normal one.
	// 35 is deliberately the same number as MonitorHoldMmHg. A hold is a
	// hold, whoever is asking for it, and two different "resting" pressures
	// in one machine is a thing nobody would be able to keep straight.
	ModeHold: {Mode: ModeHold, Low: 35, High: 35},

	// Steady and deeper: sustained vacuum, held long enough for swelling.
	//
	// THIS IS THE INSERT, NOT THE LABIA. The cup doc also describes an
	// engorgement range of 30-50 mmHg, and that is a DIFFERENT thing: the
	// shell engorging the labia majora, which Morris scheduled as a later
	// feature with its own numbers on 2026-12-25. The shell's job today is
	// grip and nothing else. These two share the word "engorge" and no
	// other property — different chamber, different volume, different
	// range, different feature.
	//
	// 55 is legal here because the insert's ceiling is the hard cap
	// (70 mmHg), not the shell's 50. ladder_test.go enforces that.
	ModeEngorge: {Mode: ModeEngorge, Low: 55, High: 55},

	// A square wave the valves can follow. 8 Hz sits mid-range, away from
	// the 13 Hz edge where a 100 ms solenoid is already marginal.
	ModePulse: {Mode: ModePulse, Low: 30, High: 45, Hz: 8},

	// Fill and release, seconds apart. 2.5s is long enough for a 16 cm3
	// chamber to actually reach each end, assuming anything at all about
	// the unmeasured curve.
	ModeAlternating: {Mode: ModeAlternating, Low: 20, High: 50, DwellSec: 2.5},
}

// ModeFor resolves a mode name.
//
// AN UNKNOWN NAME IS REFUSED, NOT DEFAULTED, including an empty one.
// Defaulting would start a mode the person did not ask for, and "engorge"
// when they said "engorgle" is the machine deciding what happens to them.
func ModeFor(name string) (Mode, error) {
	n := Mode(strings.ToLower(strings.TrimSpace(name)))
	if _, ok := profiles[n]; ok {
		return n, nil
	}
	return "", fmt.Errorf("unknown mode %q: the modes are hold, engorge, pulse, alternating", name)
}

// ProfileFor returns a mode's numbers, clamped to the ceiling.
//
// The clamp is here as well as in the regulator so a preset that asked for
// too much is caught where it is written, rather than silently becoming a
// different mode at the valve.
func ProfileFor(m Mode) (Profile, error) {
	p, ok := profiles[m]
	if !ok {
		return Profile{}, fmt.Errorf("no profile for mode %q", m)
	}
	if p.High > MaxZonePressureMmHg {
		p.High = MaxZonePressureMmHg
	}
	if p.Low > p.High {
		p.Low = p.High
	}
	if p.Low < 0 {
		p.Low = 0
	}
	return p, nil
}
