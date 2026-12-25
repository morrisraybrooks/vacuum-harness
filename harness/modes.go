package harness

import (
	"fmt"
	"strings"
)

// Mode is one of the four named presets from the cup design.
type Mode string

const (
	ModeHold Mode = "hold"

	// ENGORGEMENT IS TWO MODES, NOT ONE, because it is two different
	// tissues in two different chambers. It used to be a single "engorge"
	// holding 55 mmHg steady on the insert, which was wrong twice over:
	// steady is the one shape the evidence rules out, and the labia were
	// never addressed at all.
	ModeEngorgeClit  Mode = "engorge_clit"
	ModeEngorgeLabia Mode = "engorge_labia"

	ModePulse       Mode = "pulse"
	ModeAlternating Mode = "alternating"
)

// Bounds on a session's shape. FDA's special controls guidance for this
// device class requires a device to HAVE "maximum safe operating limits
// (e.g., total time of use, maximum vacuum limiting mechanisms)" and never
// says what they should be. These are ours.
//
// NOT BENCH CALIBRATED, and not clinically validated either: no clinical
// trial of a clitoral vacuum device has ever published its operating
// pressure or its session length.
const (
	// MaxHoldSec is the longest a single hold may last. The one number
	// every practical source agrees on: hold 30 to 60 seconds, then release.
	MaxHoldSec = 60.0

	// MaxTimeUnderCupSec bounds the whole cycle set. Practitioner guidance
	// puts total time under the cup below 15 to 20 minutes; this is the
	// conservative end. It answers FDA's FIRST named risk for this device
	// class, "unknown effects of extended use".
	MaxTimeUnderCupSec = 900.0

	// PerfusionCeilingMmHg is the top of the normal capillary perfusion
	// range, 10-35 mmHg. It is PHYSIOLOGY, not a device specification, and
	// it is the only number in this whole area that comes from measurement
	// rather than from somebody's design intent.
	//
	// It bounds STEADY modes only. A vacuum held above it indefinitely
	// opposes capillary inflow, which is the mechanism engorgement depends
	// on; a cycling mode may pass it because its release is when blood
	// returns. The shape decides the ceiling, not the number alone.
	PerfusionCeilingMmHg = 35.0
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
	return []Mode{ModeHold, ModeEngorgeClit, ModeEngorgeLabia, ModePulse, ModeAlternating}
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
	Mode Mode
	// Zone is the chamber this mode drives. A preset that does not say
	// which chamber it means is a preset that can be aimed at the wrong
	// body part.
	Zone     Zone
	Low      float64 // mmHg; equal to High for a steady mode, the release floor for a cycle
	High     float64 // mmHg; the ceiling a cycle climbs to
	Hz       float64 // pulse frequency; 0 for steady and for alternating
	DwellSec float64 // seconds held at the top; 0 for steady and for pulse

	// FirstPeak is where a cycling mode OPENS, below High.
	//
	// This exists because of the only pressure rule FDA ever wrote for this
	// device class: patient labeling must address "use of minimal vacuum to
	// achieve engorgement". The least that works, not the most that is safe.
	// A preset that opens at its ceiling breaks that rule on cycle one.
	FirstPeak float64
	// RestSec is the time spent back at Low between holds. Guidance: 20-30s.
	RestSec float64
	// Cycles is how many hold-release rounds the mode runs. Guidance: 3-5.
	Cycles int
}

// PeakAt gives the pressure cycle i climbs to, counting from 0, rising in
// even steps from FirstPeak to High. An index outside the mode's cycles is
// clamped into the band: a caller bug must not become an over-pressure.
func (p Profile) PeakAt(i int) float64 {
	if p.Cycles <= 1 || p.FirstPeak >= p.High {
		return p.High
	}
	if i <= 0 {
		return p.FirstPeak
	}
	if i >= p.Cycles-1 {
		return p.High
	}
	step := (p.High - p.FirstPeak) / float64(p.Cycles-1)
	return p.FirstPeak + step*float64(i)
}

// TotalSec is how long the whole mode keeps tissue under vacuum.
func (p Profile) TotalSec() float64 {
	if p.Cycles <= 0 {
		return 0
	}
	return float64(p.Cycles) * (p.DwellSec + p.RestSec)
}

// Steady reports whether this mode holds one pressure rather than moving
// between two.
func (p Profile) Steady() bool { return p.Hz == 0 && p.DwellSec == 0 && p.Cycles == 0 }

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
	ModeHold: {Mode: ModeHold, Zone: ZoneInsert, Low: 35, High: 35},

	// ENGORGEMENT, AND WHY IT IS A CYCLE.
	//
	// This was one mode holding 55 mmHg steady. The research Morris asked
	// for on 2026-12-25 says a steady hold is the single shape no source
	// supports, for a reason that is physiology rather than caution:
	// capillary perfusion pressure is 10-35 mmHg, so a vacuum held well
	// above it and never released opposes the inflow that engorgement IS.
	// You get stasis, not filling. The NPWT animal data has the same shape
	// — more granulation at 125 mmHg than at either 25 or 500.
	//
	// Every practical source describes the same cycle instead: build to a
	// comfortable level, hold 30-60s, release FULLY, wait 20-30s, repeat
	// three to five times, keeping total time under the cup below 15-20
	// minutes, each cycle a little higher than the last.
	//
	// The peak climbs from FirstPeak to High across the cycles, which is
	// FDA's "minimal vacuum to achieve engorgement" expressed as a schedule:
	// the early cycles are often enough, and nothing reaches the ceiling
	// unless the whole set runs.
	//
	// 4 cycles x (45s + 25s) = 280s under the cup, well inside the cap.
	ModeEngorgeClit: {
		Mode: ModeEngorgeClit, Zone: ZoneInsert,
		Low: 0, FirstPeak: 20, High: 50,
		DwellSec: 45, RestSec: 25, Cycles: 4,
	},

	// THE LABIA CYCLE CANNOT RELEASE ALL THE WAY, and this is the one place
	// the protocol above is deliberately not followed.
	//
	// The shell's vacuum is what holds the cup on the body. "Release fully"
	// on the shell means the cup falls off mid-session with the insert still
	// hooked into tissue by its undercut (InsertUndercutMm). So this cycles between the
	// grip floor and the engorge level, never to zero.
	//
	// NOTHING IN THE RESEARCH COVERS A PARTIAL-RELEASE CYCLE. Whether 10
	// mmHg is enough of a release to let blood back in is unmeasured, and it
	// is the first thing to check on the bench. The alternative — venting
	// the shell between holds — is worse, not safer.
	ModeEngorgeLabia: {
		Mode: ModeEngorgeLabia, Zone: ZoneShell,
		Low: ShellFloorMmHg, FirstPeak: 20, High: ShellCeilingMmHg,
		DwellSec: 45, RestSec: 25, Cycles: 4,
	},

	// A square wave the valves can follow. 8 Hz sits mid-range, away from
	// the 13 Hz edge where a 100 ms solenoid is already marginal.
	ModePulse: {Mode: ModePulse, Zone: ZoneInsert, Low: 30, High: 45, Hz: 8},

	// Fill and release, seconds apart. 2.5s is long enough for a 16 cm3
	// chamber to actually reach each end, assuming anything at all about
	// the unmeasured curve.
	ModeAlternating: {Mode: ModeAlternating, Zone: ZoneInsert, Low: 20, High: 50, DwellSec: 2.5},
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
	// A BARE "engorge" IS AMBIGUOUS AND MUST NOT BE GUESSED. It named one
	// mode until 2026-12-25 and now spans two chambers, so resolving it to
	// either one picks a body part on the caller's behalf. An agent or a UI
	// still carrying the old word gets told what to say instead.
	if n == "engorge" {
		return "", fmt.Errorf("mode %q no longer says which chamber: use %q for the clitoris or %q for the labia", name, ModeEngorgeClit, ModeEngorgeLabia)
	}
	names := make([]string, 0, len(profiles))
	for _, m := range AllModes() {
		names = append(names, string(m))
	}
	return "", fmt.Errorf("unknown mode %q: the modes are %s", name, strings.Join(names, ", "))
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
