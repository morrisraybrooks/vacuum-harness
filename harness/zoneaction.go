package harness

import (
	"fmt"
	"strings"
)

// Zone names a chamber an action may address.
type Zone string

// ZoneInsert is the clitoral cylinder, and it is the ONLY zone an agent can
// name.
//
// There is deliberately no ZoneShell and no ZoneTank. The shell is the zone
// that holds the cup on a body and AntiDetachmentMonitor owns it; the tank
// is the reservoir and TankRegulator owns it. Neither is a constant here,
// because the safest way to stop an agent reaching something is for the
// vocabulary not to contain it.
const ZoneInsert Zone = "insert"

// MaxZonePressureMmHg is the ceiling any agent-commanded zone pressure is
// clamped to. It mirrors limits.MaxPressureStimulationMmHg; it is restated
// rather than imported so this package does not depend on safety, and
// zoneaction_test.go fails if they drift.
const MaxZonePressureMmHg = 70.0

// insertAliases are the names a model is likely to reach for.
var insertAliases = map[string]bool{
	"insert": true, "inner": true, "cylinder": true, "clitoral": true,
	"clit": true, "inner_chamber": true,
}

// refusedZones are the chambers an agent may NOT address, listed by name so
// the error can say why rather than "unknown zone".
var refusedZones = map[string]string{
	"shell":         "the shell holds the cup on and is owned by the anti-detachment monitor",
	"outer":         "the shell holds the cup on and is owned by the anti-detachment monitor",
	"outer_chamber": "the shell holds the cup on and is owned by the anti-detachment monitor",
	"avl":           "the AVL is the shell's sensor, not a zone you can drive",
	"tank":          "the tank is the reservoir and is owned by the tank regulator",
	"reservoir":     "the tank is the reservoir and is owned by the tank regulator",
}

// ZoneFor resolves a zone name from an action's params.
//
// An empty name means the insert. Every existing action — set_intensity,
// pulse — predates zones and carries none, and they must keep working:
// every cap, ramp limiter, user limit and safeword path in the chat harness
// operates on them. Defaulting is safe precisely because the shell cannot be
// reached by name either.
//
// NAMING THE SHELL IS AN ERROR, not a silent remap to the insert. A model
// that asked for the shell asked for the wrong thing; an error it reads on
// its next turn teaches it that, and a silent remap teaches it the request
// worked. An unknown name is refused for the same reason — guessing would
// eventually guess the shell.
func ZoneFor(name string) (Zone, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return ZoneInsert, nil
	}
	if insertAliases[n] {
		return ZoneInsert, nil
	}
	if why, refused := refusedZones[n]; refused {
		return "", fmt.Errorf("zone %q cannot be commanded: %s", name, why)
	}
	return "", fmt.Errorf("unknown zone %q: the only zone you can address is %q", name, ZoneInsert)
}

// IntensityToMmHg converts the agent-facing 0..1 scale to a zone pressure.
//
// NOT BENCH CALIBRATED. This is the duty-to-mmHg curve the design calls for
// and nobody has measured. It is a straight line to the ceiling, which is
// the least surprising guess and almost certainly not what the hardware
// does: a diaphragm pump into a fixed volume is not linear, and the insert
// (16.0-30.2 cm3) and the shell (330.2 cm3) do not share a response.
//
// THIS NUMBER DECIDES WHAT THE MACHINE DOES TO A BODY when a model says 0.8.
// Until a bench session replaces it, treat any pressure it reports as a
// label rather than a measurement.
//
// What IS guaranteed without hardware, and tested: zero means zero, it never
// exceeds the ceiling, and it never goes backwards — a model asking for more
// must never receive less.
func IntensityToMmHg(intensity float64) float64 {
	if intensity <= 0 {
		return 0
	}
	if intensity > 1 {
		intensity = 1
	}
	return intensity * MaxZonePressureMmHg
}
