package harness

import (
	"math"
	"strings"
	"testing"
)

func TestTheShellCanNowBeNamed(t *testing.T) {
	z, err := ZoneFor("shell")
	if err != nil {
		t.Fatalf("shell refused: %v", err)
	}
	if z != ZoneShell {
		t.Errorf("got %q, want %q", z, ZoneShell)
	}
}

func TestShellAliasesResolve(t *testing.T) {
	for _, n := range []string{"shell", "outer", "outer_chamber", "SHELL", " outer "} {
		if z, err := ZoneFor(n); err != nil || z != ZoneShell {
			t.Errorf("%q gave (%q, %v), want shell", n, z, err)
		}
	}
}

func TestTheTankIsStillRefused(t *testing.T) {
	for _, n := range []string{"tank", "reservoir", "avl"} {
		if _, err := ZoneFor(n); err == nil {
			t.Errorf("%q was accepted; the tank is the regulator's", n)
		}
	}
}

func TestBelowTheFloorClampsUpAndSaysSo(t *testing.T) {
	got, why := ClampShellPressure(5, true)
	if got != ShellFloorMmHg {
		t.Errorf("got %.1f, want %.1f", got, ShellFloorMmHg)
	}
	if why == "" {
		t.Error("clamped silently; the Operator must be told")
	}
}

func TestAboveTheCeilingClampsDown(t *testing.T) {
	got, why := ClampShellPressure(70, true)
	if got != ShellCeilingMmHg {
		t.Errorf("got %.1f, want %.1f", got, ShellCeilingMmHg)
	}
	if why == "" {
		t.Error("clamped silently")
	}
}

func TestInsideTheBandIsUntouched(t *testing.T) {
	got, why := ClampShellPressure(30, true)
	if got != 30 {
		t.Errorf("got %.1f, want 30", got)
	}
	if why != "" {
		t.Errorf("reported %q for an in-band value", why)
	}
}

// REVIEW FOCUS 1. With the insert vented there is nothing to hold on to,
// and clamping up to 10 would re-grip a cup being removed.
func TestWithTheInsertAtZeroTheFloorDoesNotApply(t *testing.T) {
	got, _ := ClampShellPressure(0, false)
	if got != 0 {
		t.Errorf("got %.1f, want 0: the floor must not re-grip a cup coming off", got)
	}
}

// REVIEW FOCUS 2. NaN compares false against every bound.
func TestNaNDoesNotSlipThroughTheFloor(t *testing.T) {
	got, why := ClampShellPressure(math.NaN(), true)
	if got < ShellFloorMmHg || got > ShellCeilingMmHg {
		t.Errorf("NaN produced %v, outside the band", got)
	}
	if why == "" {
		t.Error("NaN accepted silently")
	}
}

func TestNegativeClampsToTheFloor(t *testing.T) {
	if got, _ := ClampShellPressure(-20, true); got != ShellFloorMmHg {
		t.Errorf("got %.1f, want %.1f", got, ShellFloorMmHg)
	}
}

// THE TRIPWIRE: THE SHELL'S NAME AND ITS CLAMP MUST SHIP TOGETHER.
//
// The spec's anti-goal is "shipping a shell setpoint the Operator can reach
// before shipping the clamp that bounds it". Today neither is reachable:
// ZoneFor has no production caller, so nothing from the six slices or from
// this work touches hardware.
//
// The hazard is the DAY someone wires it. ZoneFor and ClampShellPressure are
// separate functions, so a wiring that resolves a zone and forgets the clamp
// would ship exactly the anti-goal, and nothing would fail. This test is the
// thing that fails.
//
// It reads the package's own source, following readSource's existing use for
// the uncalibrated-constant check. If it fires, the fix is not to delete it:
// it is to call ClampShellPressure on the path that just gained a ZoneFor.
func TestNamingTheShellAndClampingItAreWiredTogether(t *testing.T) {
	var zoneForCallers, clampCallers []string

	for _, name := range goSourceFiles(t) {
		if strings.HasSuffix(name, "_test.go") || name == "zoneaction.go" {
			continue
		}
		src := readSource(t, name)
		if strings.Contains(src, "ZoneFor(") {
			zoneForCallers = append(zoneForCallers, name)
		}
		if strings.Contains(src, "ClampShellPressure(") {
			clampCallers = append(clampCallers, name)
		}
	}

	if len(zoneForCallers) > 0 && len(clampCallers) == 0 {
		t.Errorf("ZoneFor is now called from %v, and ClampShellPressure from nowhere.\n"+
			"A shell setpoint is reachable and unbounded. Call ClampShellPressure on that path.",
			zoneForCallers)
	}
}
