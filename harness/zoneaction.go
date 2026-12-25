package harness

import (
	"fmt"
	"math"
	"strings"
)

// Zone names a chamber an action may address.
type Zone string

// ZoneInsert is the clitoral cylinder: the sensation.
const ZoneInsert Zone = "insert"

// ZoneShell is the outer horseshoe, and it is the zone that holds the cup
// on a body.
//
// IT WAS DELIBERATELY ABSENT UNTIL 2026-12-25. The earlier design stopped an
// agent reaching the shell by leaving the word out of the vocabulary. Morris
// decided the Operator should drive both zones and should own
// anti-detachment, so the word is here now — and a bound replaced the
// refusal. The shell is still the thing holding the cup to a body, and an
// Operator that could take it to zero could detach the cup from a body with
// a 4 mm insert undercut hooked into it. ClampShellPressure is what makes
// that impossible, and it is not optional: naming the shell without
// clamping it is the one sequencing mistake the spec names as an anti-goal.
const ZoneShell Zone = "shell"

// The shell's grip band. NOT BENCH CALIBRATED.
//
// Morris set the floor at 10 after first saying 0.9 and correcting himself:
// at 0.9 the shell is effectively vented and the cup detaches from the lips.
// The ceiling is the top of the working range; the 75 mmHg hard cap and the
// 80 mmHg emergency trip both still sit above it.
//
// 10-50 is GRIP ONLY. Engorging the labia is a later feature with its own
// numbers, not something the shell does as a side effect of holding on.
const (
	ShellFloorMmHg   = 10.0
	ShellCeilingMmHg = 50.0
)

// InsertUndercutMm is the clitoral insert's undercut per side.
//
// It is the reason the shell floor exists: under vacuum the undercut hooks
// into tissue, so dropping the grip while the insert is engaged does not
// release a cup, it hangs one off a body. The figure was spelled out in
// three separate places before this constant existed.
const InsertUndercutMm = 4.0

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

// shellAliases are the names a model is likely to reach for when it means
// the outer horseshoe.
var shellAliases = map[string]bool{
	"shell": true, "outer": true, "outer_chamber": true,
}

// refusedZones are the chambers an agent may NOT address, listed by name so
// the error can say why rather than "unknown zone".
//
// The shell left this map on 2026-12-25; the tank and the AVL did not. The
// tank is stored energy behind a valve and TankRegulator owns its band; the
// AVL is the shell's sensor rather than a chamber, so "set the AVL" is a
// category error however it is bounded.
var refusedZones = map[string]string{
	"avl":       "the AVL is the shell's sensor, not a zone you can drive",
	"tank":      "the tank is the reservoir and is owned by the tank regulator",
	"reservoir": "the tank is the reservoir and is owned by the tank regulator",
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
	if shellAliases[n] {
		return ZoneShell, nil
	}
	if why, refused := refusedZones[n]; refused {
		return "", fmt.Errorf("zone %q cannot be commanded: %s", name, why)
	}
	return "", fmt.Errorf("unknown zone %q: the zones you can address are %q and %q", name, ZoneInsert, ZoneShell)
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

// ClampShellPressure bounds a shell setpoint to the grip band and reports
// whether it had to change it.
//
// IT CLAMPS, IT DOES NOT REFUSE. A refusal makes the Operator retry or stall
// mid-scene; a clamp keeps the machine moving and still tells the agent it
// reached for something it could not have. This is what Session.cap already
// does with intensity.
//
// insertEngaged is the whole reason the floor exists. The floor stops the
// grip being dropped while a body is hooked onto the insert's 4 mm undercut.
// With the insert vented there is nothing to hold on to, and clamping up to
// the floor would re-grip a cup someone is trying to take off — so when
// insertEngaged is false the floor does not apply. The ceiling always does.
//
// A NaN is treated as out of band and reported. It is checked FIRST because
// a NaN compares false against every < and >, so every bound below would
// pass it through untouched.
func ClampShellPressure(mmHg float64, insertEngaged bool) (float64, string) {
	if math.IsNaN(mmHg) {
		return ShellFloorMmHg, fmt.Sprintf(
			"a shell pressure that is not a number was replaced with the floor, %.0f mmHg", ShellFloorMmHg)
	}
	if mmHg > ShellCeilingMmHg {
		return ShellCeilingMmHg, fmt.Sprintf(
			"the shell was asked for %.1f mmHg and clamped down to its ceiling, %.0f", mmHg, ShellCeilingMmHg)
	}
	if insertEngaged && mmHg < ShellFloorMmHg {
		return ShellFloorMmHg, fmt.Sprintf(
			"the shell was asked for %.1f mmHg and clamped up to its floor, %.0f: the insert is engaged and the shell is what holds the cup on",
			mmHg, ShellFloorMmHg)
	}
	if mmHg < 0 {
		return 0, fmt.Sprintf("a negative shell pressure (%.1f) was replaced with 0", mmHg)
	}
	return mmHg, ""
}
