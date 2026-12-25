package harness

import (
	"strings"
	"testing"
)

// EVERY MODE'S PRESSURES ARE INSIDE THE CEILING.
//
// A preset is a number somebody wrote down once and nobody re-reads. These
// four decide what the machine does to a body when a model says "engorge",
// so the ceiling is checked here as well as in the regulator — a preset that
// asked for 90 would otherwise be silently clamped, and the mode would not
// be the mode anybody designed.
func TestEveryModeStaysUnderTheCeiling(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Errorf("mode %q has no profile: %v", m, err)
			continue
		}
		if p.High > MaxZonePressureMmHg {
			t.Errorf("mode %q high = %.1f, above the %.1f ceiling", m, p.High, MaxZonePressureMmHg)
		}
		if p.Low < 0 || p.Low > p.High {
			t.Errorf("mode %q band is %.1f-%.1f, which is not a band", m, p.Low, p.High)
		}
	}
}

// THE CLAMP IN ProfileFor ACTUALLY CLAMPS.
//
// The four shipped presets all sit under the ceiling, so removing the clamp
// breaks none of the other tests — I found that by removing it and watching
// nothing fail. That makes the clamp untested defensive code, which is the
// same category of thing as a t.Log tripwire: present, reassuring, and
// unproven.
//
// This test is in-package, so it can put a deliberately illegal preset in
// the map and check the clamp catches it on the way out. That is the only
// way to exercise the branch without shipping a bad preset.
func TestProfileForClampsAPresetThatIsTooHigh(t *testing.T) {
	const bad Mode = "test-only-overpressure"
	profiles[bad] = Profile{Mode: bad, Low: 10, High: 500}
	defer delete(profiles, bad)

	p, err := ProfileFor(bad)
	if err != nil {
		t.Fatalf("ProfileFor(%q): %v", bad, err)
	}
	if p.High > MaxZonePressureMmHg {
		t.Errorf("a 500 mmHg preset came back as %.1f; the clamp did not clamp", p.High)
	}
}

// AN UNKNOWN MODE IS REFUSED, NOT DEFAULTED.
//
// Defaulting would start a mode the person did not ask for. "Engorge" when
// they said "engorgle" is the machine choosing what happens to them.
func TestAnUnknownModeIsRefused(t *testing.T) {
	for _, name := range []string{"engorgle", "harder", "max", "", "milk"} {
		if _, err := ModeFor(name); err == nil {
			t.Errorf("unknown mode %q was accepted", name)
		}
	}
}

// THE FOUR NAMED MODES RESOLVE.
// There are five now, not four: "engorge" split into one mode per chamber
// on 2026-12-25. A bare "engorge" is deliberately NOT in this list — it is
// refused, and TestABareEngorgeIsRefusedAndSaysWhichToPick covers that.
// The purpose here is unchanged: every real name resolves, and the parser
// stays tolerant of case and surrounding space.
func TestTheFiveModesResolve(t *testing.T) {
	names := []string{"HOLD", " pulse ", "  Engorge_Clit  ", "ENGORGE_LABIA"}
	for _, m := range AllModes() {
		names = append(names, string(m))
	}
	for _, name := range names {
		if _, err := ModeFor(name); err != nil {
			t.Errorf("mode %q was refused: %v", name, err)
		}
	}
}

// HOLD AND ENGORGE ARE STEADY; PULSE AND ALTERNATING MOVE.
//
// A steady mode with a frequency would be a pulse wearing the wrong name,
// and a moving mode with no frequency would just sit there.
func TestSteadyModesDoNotOscillate(t *testing.T) {
	for _, tc := range []struct {
		mode   Mode
		steady bool
	}{
		{ModeHold, true},
		// ENGORGEMENT USED TO BE LISTED HERE AS STEADY, and that was the
		// bug: a steady hold is the one shape the research rules out. Both
		// engorge modes now cycle, so both are not steady. See
		// engorge_test.go for why.
		{ModeEngorgeClit, false},
		{ModeEngorgeLabia, false},
		{ModePulse, false},
		{ModeAlternating, false},
	} {
		p, err := ProfileFor(tc.mode)
		if err != nil {
			t.Fatalf("mode %q: %v", tc.mode, err)
		}
		if got := p.Steady(); got != tc.steady {
			t.Errorf("mode %q Steady() = %v, want %v", tc.mode, got, tc.steady)
		}
	}
}

// HOLD IS GENTLER THAN ENGORGE, because that is the only thing that
// distinguishes them and the names promise it.
func TestHoldIsGentlerThanEngorge(t *testing.T) {
	h, _ := ProfileFor(ModeHold)
	for _, m := range []Mode{ModeEngorgeClit, ModeEngorgeLabia} {
		e, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if !(h.High < e.High) {
			t.Errorf("hold high %.1f is not below %s high %.1f; the names promise otherwise",
				h.High, m, e.High)
		}
	}
}

// ALTERNATING IS MEASURED IN SECONDS OF DWELL, NOT IN Hz.
//
// This is the one place building slice 6 changed the design. PulseGenerator
// clamps to 5-13 Hz because below 5 Hz the chamber equalises and it stops
// being a pulse. For Alternating, equalising is the entire point: it is
// meant to fill and release, not to vibrate. Expressed as a frequency it
// would be clamped up to 5 Hz and become a Pulse.
//
// So Alternating carries DwellSec and no Hz, and drives the zone regulator's
// target directly rather than through PulseGenerator. That keeps the 5-13 Hz
// clamp honest for the thing it was written for.
func TestAlternatingDwellsInSecondsAndPulseDoesNot(t *testing.T) {
	a, _ := ProfileFor(ModeAlternating)
	if a.DwellSec <= 0 {
		t.Error("alternating has no dwell; it cannot fill and release")
	}
	if a.Hz != 0 {
		t.Errorf("alternating has Hz = %.1f; expressed as a frequency it would be clamped to 5 Hz and become a pulse", a.Hz)
	}

	p, _ := ProfileFor(ModePulse)
	if p.Hz < MinPulseHzForModes || p.Hz > MaxPulseHzForModes {
		t.Errorf("pulse Hz = %.1f, outside the %.0f-%.0f the valves can follow",
			p.Hz, MinPulseHzForModes, MaxPulseHzForModes)
	}
	if p.DwellSec != 0 {
		t.Errorf("pulse has a dwell of %.1fs; a pulse is a frequency, not a dwell", p.DwellSec)
	}
}

// THE PRESETS SAY THEY ARE GUESSES.
func TestTheModePresetsAdmitTheyAreUncalibrated(t *testing.T) {
	src := readSource(t, "modes.go")
	if !strings.Contains(strings.ToUpper(src), "NOT BENCH CALIBRATED") {
		t.Error("the mode presets do not say they are uncalibrated")
	}
}
