// Pressure supervision for a live session.
//
// A session used to drive the pump blind: nothing here or in machine/ read a
// pressure sensor, and the only thing watching was cmd/estop, which cannot
// run alongside a session because it claims every output line. This is the
// in-process answer — see
// docs/superpowers/specs/2026-12-24-session-pressure-supervision-design.md.
//
// Three rungs, lowest first:
//
//   - Watching    normal operation
//   - BackedOff   pump duty forced to zero, session continues
//   - Stopping    vent, end the session, say why
//
// The hard rung is deliberately below cmd/estop's 78 mmHg trip: the MCP3008
// front end rails at about 78.8 mmHg, so a session-level threshold up there
// would be deciding on readings from a saturated sensor.
package harness

import (
	"fmt"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety/limits"
)

// Rung is how far up the pressure ladder a session currently is.
type Rung int

const (
	// RungWatching is normal operation, below the warning threshold.
	RungWatching Rung = iota
	// RungBackedOff means pump duty is held at zero while pressure falls.
	RungBackedOff
	// RungStopping means the session is over: vent and say why.
	RungStopping
)

// String names the rung for the API and the UI.
func (r Rung) String() string {
	switch r {
	case RungWatching:
		return "watching"
	case RungBackedOff:
		return "backed_off"
	case RungStopping:
		return "stopping"
	default:
		return fmt.Sprintf("rung(%d)", int(r))
	}
}

// Thresholds is the ladder, in mmHg.
type Thresholds struct {
	// WarnMmHg is where backing off starts. At or above, not past.
	WarnMmHg float64
	// StopMmHg is where the session ends.
	StopMmHg float64
	// HysteresisMmHg is how far below WarnMmHg pressure must fall before
	// Watching resumes, so a reading sitting on the threshold cannot
	// oscillate between rungs.
	HysteresisMmHg float64
	// ClimbMmHgPerSec is the rate above which pressure is rising fast
	// enough to skip backing off and stop outright.
	ClimbMmHgPerSec float64
}

// DefaultThresholds is the ladder from config/harness.yaml: warn at the
// file's warning_threshold_mmhg, stop at its max_pressure_mmhg, with the
// hysteresis already in safety/limits.
func DefaultThresholds() Thresholds {
	return Thresholds{
		WarnMmHg:        60,
		StopMmHg:        70,
		HysteresisMmHg:  limits.DefaultHysteresisMmHg,
		ClimbMmHgPerSec: 10,
	}
}

// RungFor is the rung one reading implies, given the rung already held.
//
// current matters only for the hysteresis band and for RungStopping, which is
// terminal: a session that has decided to stop does not un-decide because the
// next reading looks better.
func (t Thresholds) RungFor(mmHg float64, current Rung) Rung {
	if current == RungStopping {
		return RungStopping
	}
	if mmHg >= t.StopMmHg {
		return RungStopping
	}
	if mmHg >= t.WarnMmHg {
		return RungBackedOff
	}
	if current == RungBackedOff && mmHg >= t.WarnMmHg-t.HysteresisMmHg {
		// In the band: not high enough to be new, not low enough to clear.
		return RungBackedOff
	}
	return RungWatching
}

// Validate refuses a ladder that cannot protect anything.
func (t Thresholds) Validate() error {
	if t.WarnMmHg <= 0 || t.StopMmHg <= 0 || t.HysteresisMmHg <= 0 || t.ClimbMmHgPerSec <= 0 {
		return fmt.Errorf("pressure: every threshold must be positive, got %+v", t)
	}
	if t.WarnMmHg >= t.StopMmHg {
		return fmt.Errorf("pressure: warn %.1f mmHg must be below stop %.1f mmHg", t.WarnMmHg, t.StopMmHg)
	}
	if t.StopMmHg >= limits.EmergencyStopPressureMmHg {
		return fmt.Errorf("pressure: stop %.1f mmHg is at or above the e-stop trip %.1f mmHg, where the sensor rails; a session must not decide on saturated readings",
			t.StopMmHg, limits.EmergencyStopPressureMmHg)
	}
	if t.HysteresisMmHg >= t.WarnMmHg {
		return fmt.Errorf("pressure: hysteresis %.1f mmHg must be below warn %.1f mmHg", t.HysteresisMmHg, t.WarnMmHg)
	}
	return nil
}

// Sample is one pass over the watched channels.
//
// MmHg is the worst (highest) reading that could be trusted, and Channel the
// channel it came from. Fault is non-nil only when no channel could be
// trusted at all: one dead sensor among three is not a reason to stop, and
// three are.
type Sample struct {
	MmHg    float64
	Channel int
	Fault   error
	At      time.Time

	// Railed is true when any watched channel is pinned at the rail.
	//
	// That is NOT missing data: a railed pressure channel is the highest
	// pressure the front end can express, at or above about 78.8 mmHg. It
	// must never be dropped in favour of a healthier neighbour — channel 0
	// is the outer seal, the one on the body, and reading an off-scale
	// sensor as "ignore that one" is the spec's anti-goal with an extra
	// step. A railed channel stops the session outright.
	Railed bool
	// RailedChannel is the channel that railed, -1 when none did.
	RailedChannel int
}

// PressureChannels is the set of channels behind the pressure divider.
func PressureChannels() []int {
	out := make([]int, 0, 3)
	for ch := 0; ch < adc.ChannelCount; ch++ {
		if adc.IsPressureChannel(ch) {
			out = append(out, ch)
		}
	}
	return out
}

// TakeSample reads every channel and returns the worst trustworthy reading.
//
// A channel is faulted when the read errors or when ReadPressure returns a
// negative value, which is how the converter reports a sensor pinned at the
// rail. A railed channel must never be taken as a low pressure: read that way
// the machine speeds up exactly when the sensor has failed.
//
// Named TakeSample rather than Sample because a package cannot hold a type
// and a function of the same name.
func TakeSample(r adc.Reader, channels []int, now time.Time) Sample {
	s := Sample{At: now, Channel: -1, MmHg: -1, RailedChannel: -1}

	var lastErr error
	faulted := 0
	for _, ch := range channels {
		v, err := r.ReadPressure(ch)
		if err != nil {
			// Missing data. Tolerable while another channel still reads:
			// two sensors are still supervision.
			faulted++
			lastErr = err
			continue
		}
		if v < 0 {
			// Off the top of the scale, not missing. Recorded, never
			// skipped, and not counted as a fault — a railed sensor is a
			// reading, and the session stops on it.
			if !s.Railed {
				s.Railed, s.RailedChannel = true, ch
			}
			continue
		}
		if s.Channel < 0 || v > s.MmHg {
			s.MmHg, s.Channel = v, ch
		}
	}

	if s.Channel < 0 {
		s.MmHg = 0
		if !s.Railed {
			s.Fault = fmt.Errorf("pressure: all %d channels unreadable: %w", faulted, lastErr)
		}
	}
	return s
}

// pressureBackoffFactor is how far one back-off lowers the session's
// ceiling. Three back-offs leave about a third of the original power, which
// is a session being told plainly to calm down without being ended.
//
// The actual zero while the rung is held comes from execCapped, not from
// here: this is what is left behind after pressure falls again.
const pressureBackoffFactor = 0.7

// ThresholdsFromConfig builds a ladder from the two values in
// config/harness.yaml — warning_threshold_mmhg and max_pressure_mmhg —
// keeping the defaults for hysteresis and rate of climb, and validating the
// result.
func ThresholdsFromConfig(warn, stop float64) (Thresholds, error) {
	t := DefaultThresholds()
	t.WarnMmHg, t.StopMmHg = warn, stop
	if err := t.Validate(); err != nil {
		return Thresholds{}, err
	}
	return t, nil
}
