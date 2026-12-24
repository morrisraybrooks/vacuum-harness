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
