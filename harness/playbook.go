package harness

import (
	"fmt"
	"math"
	"strings"
)

// TurnBudgetSeconds is how long one turn may take, end to end.
//
// It lives here rather than in the HTTP handler because the playbook has to
// reason about it: a preset is longer than a turn, and an Operator that does
// not know the budget either hangs the request or quietly drops the waits.
// cmd/chat builds its context timeout from this, so there is one number.
const TurnBudgetSeconds = 100.0

// MmHgToIntensity is the inverse of IntensityToMmHg.
//
// It exists because the agents and the profiles spoke different units. Every
// preset is written in mmHg; the only pressure verb an Operator has is
// set_intensity, which takes 0..1. Nothing converted between them, so an
// Operator handed "20→50 mmHg, 4 cycles of 45s" had no defined way to turn
// that into an action — and what it did instead was emit set_pattern and
// narrate a hold that never happened.
//
// NOT BENCH CALIBRATED, exactly as much as IntensityToMmHg is not: this is
// the same straight line read backwards, and the line is a guess at a curve
// nobody has measured.
func MmHgToIntensity(mmHg float64) float64 {
	// NaN first: it compares false against every bound below, so a later
	// check would pass it straight through as a level.
	if math.IsNaN(mmHg) || mmHg <= 0 {
		return 0
	}
	if mmHg >= MaxZonePressureMmHg {
		return 1
	}
	return mmHg / MaxZonePressureMmHg
}

// patternPlaybook writes a preset as the actions the Operator actually has.
//
// THIS IS NOT AN EXECUTOR. Morris settled that the Planner and the Operator
// run the presets themselves (decision 1: a preset becomes a plan and never
// reaches hardware directly, so nothing races the Operator). A runner that
// turned a profile into timed hardware calls would be precisely the thing
// that decision forbids.
//
// So this is instruction, generated from the profile's own constants rather
// than typed out: the same numbers the picker shows, rendered in set_intensity
// levels and wait seconds instead of mmHg, because mmHg is not a thing the
// Operator can send.
func patternPlaybook(p Profile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s drives the %s. You run it yourself, with these actions:\n", p.Mode, p.Zone)

	switch {
	case p.Cycles > 0:
		rest := MmHgToIntensity(p.Low)
		for i := 0; i < p.Cycles; i++ {
			fmt.Fprintf(&b, "  round %d:  set_intensity %.2f, wait %.0f, set_intensity %.2f, wait %.0f\n",
				i+1, MmHgToIntensity(p.PeakAt(i)), p.DwellSec, rest, p.RestSec)
		}
		fmt.Fprintf(&b, "Run ONE round per turn and then stop, with \"done\": false so you come straight back. "+
			"A round is %.0f seconds of real time and a turn has about %.0f, so two rounds in one reply "+
			"would hang the session until it timed out and the waits would be dropped. "+
			"Four rounds is four turns. Do not compress them to fit: a %.0f-second hold reported "+
			"and a %.0f-second hold commanded are not the same thing, and only one of them reaches her body.\n",
			p.DwellSec+p.RestSec, TurnBudgetSeconds, p.DwellSec, p.DwellSec)
		fmt.Fprintf(&b, "Each round sits a little higher than the last; that climb IS the preset, "+
			"because the rule for this kind of device is the least vacuum that does the job, not the most it will take. "+
			"The drop to %.2f between holds is not a pause, it is the half that does the work: "+
			"blood only comes back in when the vacuum comes off.\n", rest)
	case p.Hz > 0:
		fmt.Fprintf(&b, "  pulse {\"intensity\": %.2f, \"duration_ms\": 30000} at about %.0f Hz, between %.2f and %.2f\n",
			MmHgToIntensity(p.High), p.Hz, MmHgToIntensity(p.Low), MmHgToIntensity(p.High))
	case p.DwellSec > 0:
		fmt.Fprintf(&b, "  set_intensity %.2f, wait %.0f, set_intensity %.2f, wait %.0f, and keep alternating\n",
			MmHgToIntensity(p.High), p.DwellSec, MmHgToIntensity(p.Low), p.DwellSec)
	default:
		fmt.Fprintf(&b, "  set_intensity %.2f and hold it there\n", MmHgToIntensity(p.High))
	}

	// The trailer has to match the shape. A steady preset has no rounds,
	// and telling the Operator to "not finish a round" for a mode that has
	// none is the kind of filler that teaches it to skim the whole block.
	unit := "round"
	if p.Cycles == 0 {
		unit = "step"
	}
	fmt.Fprintf(&b, "These levels are the preset at full size. Whatever cap is in force still binds: "+
		"if a %s's level is above the ceiling you have been given, run the ceiling for that %s and say so. "+
		"Stop the preset the moment she asks, and never finish a %s just because it was written down.",
		unit, unit, unit)
	return b.String()
}

// SetActivePattern records which preset the session is running, so the
// Operator's own prompt can carry its playbook.
//
// Before this, a preset reached the PLANNER as prose in the goal and nothing
// carried it any further. The Operator — the agent that actually chooses
// actions — saw a sentence mentioning mmHg, which is not a unit it can send,
// and had to invent the rest. What it invented was set_pattern, which does
// nothing, followed by narration of a hold it believed was running.
//
// An unknown mode is refused and leaves the current one alone: a caller that
// mistypes must not silently clear a preset that is running.
func (s *Session) SetActivePattern(m Mode) error {
	if _, err := ProfileFor(m); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activePattern = m
	return nil
}

// ActivePattern reports the preset in force, or "" for none.
func (s *Session) ActivePattern() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activePattern
}

// activePatternBlock is the playbook for the Operator's prompt, or "" when
// no preset is running.
func (s *Session) activePatternBlock() string {
	s.mu.Lock()
	m := s.activePattern
	s.mu.Unlock()
	if m == "" {
		return ""
	}
	p, err := ProfileFor(m)
	if err != nil {
		return ""
	}
	return "\n\nTHE PRESET YOU ARE RUNNING\n\n" + patternPlaybook(p)
}
