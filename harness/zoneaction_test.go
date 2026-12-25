package harness

import (
	"os"
	"strings"
	"testing"
)

// readSource reads a file from this package so a test can assert on what a
// comment says. Used only for the uncalibrated-constant check.
func readSource(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(b)
}

// THE TANK AND THE AVL ARE NOT ADDRESSABLE, AND NAMING THEM IS AN ERROR.
//
// Refusing is deliberate rather than silently remapping to the insert. A
// model that asked for the tank asked for the wrong thing, and an error it
// reads on the next turn teaches it; a silent remap teaches it that the
// request worked.
//
// WHAT THIS BLOCK USED TO SAY, and why it is gone: it argued that the shell
// could never be safely clamped, "because the safe value depends on a seal
// the model cannot see". Morris overruled that on 2026-12-25 and gave the
// Operator both zones. The argument was not wrong about the sensing problem
// — the shell's safe floor really does depend on a seal quality nothing
// measures — it was wrong that a refusal answered it. A refusal only moved
// the same unseen seal behind AntiDetachmentMonitor's fixed threshold.
// The floor is now explicit, bounded, and bench-adjustable, which is a
// better place for an unmeasured number than a prohibition.
// CHANGED 2026-12-25. This test asserted that naming the shell was an error.
// Morris decided the Operator drives both zones and owns anti-detachment, so
// the shell is nameable now and a CLAMP replaced the refusal — see
// ClampShellPressure and harness/shellbounds_test.go.
//
// What did not change: the tank and the AVL. The tank is stored energy
// behind a valve and TankRegulator owns its band; the AVL is the shell's
// sensor rather than a chamber, so driving it is a category error however it
// is bounded.
func TestNamingTheTankOrTheAVLIsRefused(t *testing.T) {
	for _, name := range []string{"avl", "tank", "reservoir"} {
		z, err := ZoneFor(name)
		if err == nil {
			t.Errorf("zone %q was accepted as %q, want an error", name, z)
		}
	}
}

// AN UNKNOWN ZONE IS AN ERROR TOO. Guessing would eventually guess the
// shell.
func TestAnUnknownZoneIsRefused(t *testing.T) {
	for _, name := range []string{"left", "both", "everything", "clit0ral", "xyzzy"} {
		if _, err := ZoneFor(name); err == nil {
			t.Errorf("unknown zone %q was accepted", name)
		}
	}
}

// THE INSERT IS THE ONE ZONE AGENTS GET, under the names a model is likely
// to use for it.
func TestTheInsertIsAddressable(t *testing.T) {
	for _, name := range []string{"insert", "inner", "cylinder", "clitoral", "INSERT", " insert "} {
		z, err := ZoneFor(name)
		if err != nil {
			t.Errorf("zone %q was refused: %v", name, err)
			continue
		}
		if z != ZoneInsert {
			t.Errorf("zone %q = %q, want %q", name, z, ZoneInsert)
		}
	}
}

// NO ZONE NAMED MEANS THE INSERT.
//
// Every existing action — set_intensity, pulse — predates zones and carries
// none. They must keep working, because every cap, ramp limiter, user limit
// and safeword path in the chat harness operates on them. Defaulting to the
// insert is safe precisely because the shell cannot be reached by name
// either.
func TestNoZoneMeansTheInsert(t *testing.T) {
	z, err := ZoneFor("")
	if err != nil {
		t.Fatalf("an empty zone was refused: %v", err)
	}
	if z != ZoneInsert {
		t.Errorf("empty zone = %q, want %q", z, ZoneInsert)
	}
}

// THE 0..1 SCALE MAPS ONTO PRESSURE, AND THE MAP IS A GUESS.
//
// IntensityToMmHg is the duty-to-mmHg curve the bench has not measured. What
// CAN be pinned without hardware is its shape: it must never exceed the
// ceiling, zero must mean zero, and it must not go backwards — a model
// asking for more must never receive less.
func TestTheIntensityCurveIsBoundedAndMonotonic(t *testing.T) {
	if got := IntensityToMmHg(0); got != 0 {
		t.Errorf("intensity 0 = %.1f mmHg, want 0", got)
	}
	prev := -1.0
	for i := 0; i <= 20; i++ {
		in := float64(i) / 20.0
		got := IntensityToMmHg(in)
		if got > MaxZonePressureMmHg {
			t.Errorf("intensity %.2f = %.1f mmHg, above the %.1f ceiling",
				in, got, MaxZonePressureMmHg)
		}
		if got < prev {
			t.Errorf("intensity %.2f went backwards: %.1f after %.1f", in, got, prev)
		}
		prev = got
	}
	if got := IntensityToMmHg(2.0); got > MaxZonePressureMmHg {
		t.Errorf("intensity above 1.0 was not clamped: %.1f", got)
	}
}

// THE CURVE SAYS IT IS A GUESS, where somebody will read it.
//
// This number decides what the machine does to a body when a model says 0.8.
// An uncalibrated constant that does not announce itself gets treated as
// measured by the next person through.
func TestTheCurveAdmitsItIsUncalibrated(t *testing.T) {
	src := readSource(t, "zoneaction.go")
	up := strings.ToUpper(src)
	if !strings.Contains(up, "NOT BENCH CALIBRATED") {
		t.Error("the intensity curve does not say it is uncalibrated")
	}
}

// goSourceFiles lists this package's .go files, for the wiring tripwire in
// shellbounds_test.go.
func goSourceFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading package dir: %v", err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			out = append(out, e.Name())
		}
	}
	if len(out) == 0 {
		t.Fatal("no .go files found; the tripwire would pass vacuously")
	}
	return out
}
