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

	// The outer-chamber valves, for the anti-detachment monitor. Here rather
	// than behind a type assertion so that a machine which cannot work one
	// valve at a time fails to build, instead of silently leaving the seal
	// unmonitored at runtime.
	SetOuterVacuumValve(open bool) error
	SetOuterVentValve(open bool) error
}

const (
	// maxActionPercent is the top of the consequence library's scale.
	//
	// Intensity in that library is a PERCENTAGE for the types that drive
	// hardware: reward_tens_gentle is 10.0 meaning 10%, punishment_tens_mild
	// is 30.0, punishment_tens_strong is 60.0. The ladder reads exactly as
	// its names do once you know that.
	//
	// It is NOT a percentage everywhere. The same field is a multiplier on
	// denial_extension ("1.0 // Multiplier") and a volume on the audio
	// consequences. That is why the conversion below happens per type, inside
	// the branches that actually touch hardware, and not once at the top.
	maxActionPercent = 100.0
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
//  2. The intensity is checked here as well, independently, on both sides of
//     the percent-to-fraction conversion. Two separate checks on the same
//     number, because this number is current through tissue and the
//     guardian's own limits live in a config that can be edited.
//  3. Anything not explicitly mapped fails CLOSED. A consequence type with no
//     hardware meaning reports that no hardware ran, rather than reporting
//     success for something that never happened.
func wireConsequences(d *game.ConsequenceDirector, g *safety.SafetyGuardianAgent, m actuator, lvl *intensityLevel) {
	d.SetHardwareCallback(hardwareAction(g, m, lvl))
}

// gameConfigSource reports the configuration of the game now running, and
// false when none is. GameDirector.GetCurrentGameSnapshot satisfies it.
type gameConfigSource func() (game.GameConfig, bool)

// gameConfigFrom adapts a game-session snapshot to the config source.
//
// A PAUSED OR ENDED GAME DOES NOT SOFTEN ANYTHING. Its settings describe a
// session nobody is in, and reading them would let a game that finished an
// hour ago keep suppressing a consequence, or keep halving one. Only a game
// that is actually running speaks for what happens now.
func gameConfigFrom(snapshot func() (game.GameSession, bool)) gameConfigSource {
	return func() (game.GameConfig, bool) {
		s, ok := snapshot()
		if !ok || s.State != game.GameStateRunning {
			return game.GameConfig{}, false
		}
		return s.Config, true
	}
}

// wireConsequencesWithGame is wireConsequences plus the running game's own
// settings, which the ConsequenceDirector never used to consult at all.
func wireConsequencesWithGame(d *game.ConsequenceDirector, g *safety.SafetyGuardianAgent, m actuator, lvl *intensityLevel, src gameConfigSource) {
	d.SetHardwareCallback(hardwareActionWithConfig(g, m, lvl, src))
}

// hardwareAction keeps the no-game behaviour for callers that have no
// director to ask.
func hardwareAction(g *safety.SafetyGuardianAgent, m actuator, lvl *intensityLevel) func(game.Consequence, game.ConsequenceAction) bool {
	return hardwareActionWithConfig(g, m, lvl, nil)
}

// configScale is the factor the running game applies to a consequence, and
// false when the consequence must not run at all.
//
// IT MAY ONLY SOFTEN. The presets set IntensityMultiplier from 0.5 to 1.8,
// and applying the top of that range in full would make every punishment on
// this machine up to 80% harder than it is today — a change to what the
// hardware does to a body, made by switching on a field nobody has been
// able to feel yet. Reducing fixes the dangerous direction, which is the
// beginner preset asking for 0.5 and the machine delivering full scale, and
// cannot introduce a new one.
//
// A zero or negative multiplier is nonsense rather than an instruction to
// stop, so it is ignored: a config typo must not quietly become a mute
// button that looks like a working session.
func configScale(src gameConfigSource) (float64, bool) {
	if src == nil {
		return 1, true
	}
	cfg, running := src()
	if !running {
		return 1, true
	}
	if !cfg.EnableConsequences {
		return 0, false
	}
	mult := cfg.IntensityMultiplier
	if mult <= 0 || mult >= 1 {
		return 1, true
	}
	return mult, true
}

// hardwareAction builds the callback. It is separate from wireConsequences so
// it can be exercised directly, without a test-only hook on the director.
func hardwareActionWithConfig(g *safety.SafetyGuardianAgent, m actuator, lvl *intensityLevel, src gameConfigSource) func(game.Consequence, game.ConsequenceAction) bool {
	return func(c game.Consequence, a game.ConsequenceAction) bool {
		// What the running game says about consequences, before anything is
		// asked of the guardian or the hardware.
		scale, allowed := configScale(src)
		if !allowed {
			log.Printf("consequence %q (%s): the running game has consequences switched off, refused",
				c.Name, a.Type)
			return false
		}
		// Refuse an out-of-range percentage before anyone is asked anything.
		if a.Intensity < 0 || a.Intensity > maxActionPercent {
			log.Printf("consequence %q (%s): intensity %.1f is outside 0..%.0f%%, refused",
				c.Name, a.Type, a.Intensity, maxActionPercent)
			return false
		}

		// Percent to the 0..1 fraction the hardware and the guardian's limits
		// both use. Everything from here on is a fraction, including what the
		// guardian is asked about, so one scale is compared against one scale.
		level := a.Intensity / maxActionPercent
		if level < 0 || level > maxActionIntensity {
			log.Printf("consequence %q (%s): level %.3f is outside 0..%.1f, refused",
				c.Name, a.Type, level, maxActionIntensity)
			return false
		}

		// The running game's softening, applied BEFORE the guardian is asked,
		// so what it vets is the figure the hardware will actually be given.
		if scale < 1 {
			was := level
			level *= scale
			log.Printf("consequence %q (%s): the running game softens %.3f to %.3f",
				c.Name, a.Type, was, level)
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

		// For a relative change the guardian wants the DELTA, not the target:
		// its ceiling check reads the current level and adds what is asked.
		// For everything else the level IS the request.
		asked := level
		relative := a.Type == game.TypeIntensityIncrease || a.Type == game.TypeIntensityDecrease

		// Ask the guardian. It owns the latch and the ceilings.
		resp := g.VetAction(safety.VetoRequest{
			RequestID:  a.ID,
			AgentID:    "consequence_director",
			Action:     string(a.Type),
			Intensity:  asked,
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
			err = m.Tens(level, dur)
		case game.TypePleasureBurst, game.TypeHapticPulse:
			err = m.Pulse(level, dur)
		case game.TypeIntensityIncrease, game.TypeIntensityDecrease:
			// Relative: apply the delta to what is currently set, then send
			// the ABSOLUTE result, because that is what SetIntensity takes.
			delta := level
			if a.Type == game.TypeIntensityDecrease {
				delta = -delta
			}
			target := lvl.get() + delta
			if target < 0 {
				// Asked to come down further than it is up. The machine stops;
				// it does not run backwards.
				target = 0
			}
			if target > maxActionIntensity {
				target = maxActionIntensity
			}
			if err = m.SetIntensity(target); err == nil {
				// Only record a level the hardware actually accepted.
				lvl.set(target)
				log.Printf("consequence %q (%s): %.0f%% -> level %.2f", c.Name, a.Type, a.Intensity, target)
			}
		default:
			// Audio, visual, scoring, timing, unlocks: real consequences, but
			// nothing this interface can do. Say so rather than claim success.
			return false
		}

		if err != nil {
			log.Printf("consequence %q (%s) FAILED at the hardware: %v", c.Name, a.Type, err)
			return false
		}
		if !relative {
			log.Printf("consequence %q (%s) ran: %.0f%% (%.3f) for %s", c.Name, a.Type, a.Intensity, level, dur)
		}
		return true
	}
}
