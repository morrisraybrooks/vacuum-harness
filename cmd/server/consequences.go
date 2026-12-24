package main

import (
	"log"
	"time"

	"github.com/morris/vacuum-agents/game"
	"github.com/morris/vacuum-agents/safety"
)

// actuator is what a consequence can do to the machine.
type actuator interface {
	SetIntensity(level float64) error
	Pulse(intensity float64, d time.Duration) error
	Tens(intensity float64, d time.Duration) error
	SafeState() error
}

const (
	// maxActionIntensity is the top of the hardware's scale. Intensity at the
	// actuator is a 0..1 fraction.
	maxActionIntensity = 1.0
	// maxActionDuration bounds a single actuation regardless of what a
	// consequence asks for.
	maxActionDuration = 10 * time.Second
)

// wireConsequences lets the consequence director drive the machine - through
// the safety guardian, never around it.
//
// This is the agent that makes the hardware do something to a person, so it
// is the one place where getting it wrong is not a log line. Three rules:
//
//  1. The guardian is asked every single time, and its answer is final. It
//     owns the emergency stop latch, the TENS amplitude ceiling and the
//     duration ceiling.
//  2. The intensity is checked here as well, independently. Two separate
//     checks on the same number, because this number is current through
//     tissue and the guardian's own limits live in a config that can be
//     edited.
//  3. Anything not explicitly mapped fails CLOSED. A consequence type with no
//     hardware meaning reports that no hardware ran, rather than reporting
//     success for something that never happened.
func wireConsequences(d *game.ConsequenceDirector, g *safety.SafetyGuardianAgent, m actuator) {
	d.SetHardwareCallback(hardwareAction(g, m))
}

// hardwareAction builds the callback. It is separate from wireConsequences so
// it can be exercised directly, without a test-only hook on the director.
func hardwareAction(g *safety.SafetyGuardianAgent, m actuator) func(game.Consequence, game.ConsequenceAction) bool {
	return func(c game.Consequence, a game.ConsequenceAction) bool {
		// Refuse out-of-range intensity before anyone is asked anything.
		//
		// NOTE: the shipped consequence library uses a different scale from
		// the guardian's limits - reward_tens_gentle carries Intensity 10.0
		// while MaxTensAmplitude is 0.9, and intensity_decrease carries 20.0
		// with a comment calling it a percentage. Those numbers are refused
		// here rather than rescaled. Guessing a conversion factor for a value
		// that drives current is not something to do quietly; the library
		// needs reconciling against the limits, as its own decision.
		if a.Intensity < 0 || a.Intensity > maxActionIntensity {
			log.Printf("consequence %q (%s): intensity %.2f is outside 0..%.1f, refused",
				c.Name, a.Type, a.Intensity, maxActionIntensity)
			return false
		}

		dur := time.Duration(a.DurationMs) * time.Millisecond
		if dur < 0 {
			dur = 0
		}
		if dur > maxActionDuration {
			log.Printf("consequence %q (%s): duration %s capped to %s",
				c.Name, a.Type, dur, maxActionDuration)
			dur = maxActionDuration
		}

		// Ask the guardian. It owns the latch and the ceilings.
		resp := g.VetAction(safety.VetoRequest{
			RequestID:  a.ID,
			AgentID:    "consequence_director",
			Action:     string(a.Type),
			Intensity:  a.Intensity,
			DurationMs: int(dur / time.Millisecond),
			TargetID:   c.ID,
			IsReward:   c.Category == game.CategoryReward,
			Reason:     c.Name,
		})
		if resp.Vetoed {
			log.Printf("consequence %q (%s) vetoed by the safety guardian: %s",
				c.Name, a.Type, resp.Reason)
			return false
		}

		var err error
		switch a.Type {
		case game.TypeTensShock:
			err = m.Tens(a.Intensity, dur)
		case game.TypePleasureBurst, game.TypeHapticPulse:
			err = m.Pulse(a.Intensity, dur)
		case game.TypeIntensityIncrease, game.TypeIntensityDecrease:
			// Deliberately not mapped. These are relative changes against a
			// current level this wiring does not track, and SetIntensity
			// takes an absolute one. Applying a relative value as an absolute
			// would be a silent change of meaning on the control that sets
			// how hard the machine works. It needs the director to carry the
			// current level, which it does not.
			log.Printf("consequence %q (%s): relative intensity changes are not wired; refused",
				c.Name, a.Type)
			return false
		default:
			// Audio, visual, scoring, timing, unlocks: real consequences, but
			// nothing this interface can do. Say so rather than claim success.
			return false
		}

		if err != nil {
			log.Printf("consequence %q (%s) FAILED at the hardware: %v", c.Name, a.Type, err)
			return false
		}
		log.Printf("consequence %q (%s) ran: intensity %.2f for %s", c.Name, a.Type, a.Intensity, dur)
		return true
	}
}
