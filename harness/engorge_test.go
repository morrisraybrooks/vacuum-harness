package harness

import "testing"

// WHAT THE RESEARCH ACTUALLY SAID, and why these tests exist.
//
// Morris asked for engorgement to follow prior experience rather than a
// number somebody reasoned to. The research on 2026-12-25 found:
//
//   - FDA created 21 CFR 884.5970 for exactly this device class and set NO
//     pressure limit. The risks it named are "unknown effects of extended
//     use, and improper use of the device due to misplacement, or use of the
//     device over compromised tissue." Duration, placement, tissue state.
//     Not the pressure number.
//   - No clinical trial of a clitoral vacuum device has ever published its
//     operating pressure. Not Billups 2001, not the irradiated-cervix study,
//     not the 2023 FGM trial.
//   - Practitioner guidance is unanimous on STRUCTURE and silent on pressure:
//     build to a comfortable level, hold 30 to 60 seconds, release FULLY,
//     wait 20 to 30 seconds, repeat three to five times, and keep total time
//     under the cup below 15 to 20 minutes.
//
// So engorgement is a CYCLE, not a pressure. A steady hold is the one shape
// every practical source rules out, and it is what ModeEngorge used to be:
// Low 55, High 55, forever. These tests pin the shape.
func TestEngorgementIsCyclicAndNeverASteadyHold(t *testing.T) {
	for _, m := range []Mode{ModeEngorgeClit, ModeEngorgeLabia} {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if p.Steady() {
			t.Errorf("%s is a steady hold; every practical source says engorgement is hold-release-rest, repeated", m)
		}
		if p.DwellSec <= 0 || p.RestSec <= 0 {
			t.Errorf("%s has hold %.0fs rest %.0fs; a cycle needs both", m, p.DwellSec, p.RestSec)
		}
		if p.Cycles < 3 {
			t.Errorf("%s runs %d cycles; the guidance is three to five", m, p.Cycles)
		}
		if p.High <= p.Low {
			t.Errorf("%s has High %.0f not above Low %.0f; nothing cycles", m, p.High, p.Low)
		}
	}
}

// THE HOLD CAP IS THE ONE NUMBER EVERY SOURCE AGREES ON: 60 seconds.
func TestNoModeHoldsLongerThanSixtySeconds(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if p.DwellSec > MaxHoldSec {
			t.Errorf("%s holds %.0fs; the cap is %.0fs", m, p.DwellSec, MaxHoldSec)
		}
	}
}

// "Unknown effects of extended use" is FDA's FIRST named risk. Total time
// under the cup is the thing it points at, and no mode may blow it.
func TestTotalTimeUnderTheCupIsBounded(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if got := p.TotalSec(); got > MaxTimeUnderCupSec {
			t.Errorf("%s runs %.0fs under the cup; the cap is %.0fs", m, got, MaxTimeUnderCupSec)
		}
	}
}

// TWO ENGORGE MODES, TWO CHAMBERS. Morris asked for one for the clitoris and
// one for the labia. They are different tissue in different chambers and they
// must not be the same preset wearing two names.
func TestEachEngorgeModeNamesItsOwnChamber(t *testing.T) {
	clit, err := ProfileFor(ModeEngorgeClit)
	if err != nil {
		t.Fatalf("ProfileFor(clit): %v", err)
	}
	labia, err := ProfileFor(ModeEngorgeLabia)
	if err != nil {
		t.Fatalf("ProfileFor(labia): %v", err)
	}
	if clit.Zone != ZoneInsert {
		t.Errorf("clitoral engorgement drives %q; the clitoris is in the insert", clit.Zone)
	}
	if labia.Zone != ZoneShell {
		t.Errorf("labia engorgement drives %q; the labia are under the shell", labia.Zone)
	}
}

func TestEveryModeNamesTheChamberItDrives(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if p.Zone != ZoneInsert && p.Zone != ZoneShell {
			t.Errorf("%s drives zone %q, which is neither chamber", m, p.Zone)
		}
	}
}

// THE INSERT RELEASES ALL THE WAY. "Release fully" is the literal wording,
// and the reason is perfusion: capillary pressure is 10-35 mmHg, so a cycle
// that never returns to zero never lets blood back in, and engorgement turns
// into stasis.
func TestTheClitoralCycleReleasesCompletely(t *testing.T) {
	p, err := ProfileFor(ModeEngorgeClit)
	if err != nil {
		t.Fatalf("ProfileFor: %v", err)
	}
	if p.Low != 0 {
		t.Errorf("the clitoral cycle bottoms out at %.1f mmHg; the guidance is a full release to 0", p.Low)
	}
}

// AND THE SHELL DOES NOT, BECAUSE THE SHELL IS LOAD-BEARING.
//
// This is the one place the practitioner protocol CANNOT be followed, and the
// reason is mechanical, not cautious: the shell's vacuum is what holds the
// cup on the body. A full release drops the cup mid-session, with the insert
// still hooked into tissue by its 4 mm undercut. So labia engorgement cycles
// between the grip floor and the engorge level, never to zero.
//
// Nothing in the research covers a partial-release cycle. This is a deviation
// from the only protocol that exists, forced by the hardware.
func TestTheLabiaCycleNeverReleasesTheGripThatHoldsTheCupOn(t *testing.T) {
	p, err := ProfileFor(ModeEngorgeLabia)
	if err != nil {
		t.Fatalf("ProfileFor: %v", err)
	}
	if p.Low < ShellFloorMmHg {
		t.Errorf("the labia cycle drops to %.1f mmHg, below the %.1f floor; the cup comes off the body", p.Low, ShellFloorMmHg)
	}
	if p.High > ShellCeilingMmHg {
		t.Errorf("the labia cycle peaks at %.1f mmHg, above the shell ceiling %.1f", p.High, ShellCeilingMmHg)
	}
}

// A BARE "engorge" NO LONGER MEANS ANYTHING. It used to be one mode. Now the
// word alone does not say which chamber, and guessing picks a body part.
func TestABareEngorgeIsRefusedAndSaysWhichToPick(t *testing.T) {
	_, err := ModeFor("engorge")
	if err == nil {
		t.Fatal("ModeFor(\"engorge\") resolved; it is ambiguous and must not pick a chamber on its own")
	}
	msg := err.Error()
	for _, want := range []string{string(ModeEngorgeClit), string(ModeEngorgeLabia)} {
		if !contains(msg, want) {
			t.Errorf("the refusal %q does not name %q, so it does not say what to use instead", msg, want)
		}
	}
	// AND IT MUST BE THE MIGRATION MESSAGE, NOT THE GENERIC ONE.
	//
	// A probe removing the ambiguity guard broke none of this test, because
	// the fallback "unknown mode" error lists every mode from AllModes() and
	// so happens to name both engorge modes too. That made the guard look
	// load-bearing when the test could not tell it apart from the fallback.
	//
	// The difference matters to the caller the guard exists for: something
	// still saying "engorge" is not using an unknown word, it is using a
	// word that SPLIT, and the message should say which half it wants.
	if !contains(msg, "which chamber") {
		t.Errorf("the refusal %q is the generic unknown-mode message; a caller still saying \"engorge\" needs to be told the word split, not that it was never valid", msg)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// FDA'S ACTUAL PRESSURE DOCTRINE, and it is a principle rather than a number.
//
// The Class II Special Controls Guidance Document for Clitoral Engorgement
// Devices (FDA, issued 2000-07-03, document 1144) requires patient labeling
// to address "use of minimal vacuum to achieve engorgement."
//
// That is the answer to "what pressure": THE LEAST THAT WORKS. Not the most
// that is safe. FDA sets no ceiling anywhere in the regulation or the
// guidance — it requires that a device HAVE "maximum vacuum limiting
// mechanisms" and "total time of use" limits, without ever saying what they
// should be.
//
// So a cycle that opens at its ceiling violates the one rule the regulator
// actually wrote down. It has to start low and climb only as far as it must,
// which is also what practitioner guidance independently describes: "slightly
// more pressure than cycle one if it felt good."
func TestTheCycleStartsLowAndClimbs(t *testing.T) {
	for _, m := range []Mode{ModeEngorgeClit, ModeEngorgeLabia} {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if p.FirstPeak >= p.High {
			t.Errorf("%s opens at %.0f with a ceiling of %.0f; it must start below the ceiling and climb", m, p.FirstPeak, p.High)
		}
		first, last := p.PeakAt(0), p.PeakAt(p.Cycles-1)
		if first != p.FirstPeak {
			t.Errorf("%s: first cycle peaks at %.1f, want the opening peak %.1f", m, first, p.FirstPeak)
		}
		if last != p.High {
			t.Errorf("%s: last cycle peaks at %.1f, want the ceiling %.1f", m, last, p.High)
		}
		for i := 1; i < p.Cycles; i++ {
			if p.PeakAt(i) <= p.PeakAt(i-1) {
				t.Errorf("%s: cycle %d peaks at %.1f, not above cycle %d at %.1f", m, i, p.PeakAt(i), i-1, p.PeakAt(i-1))
			}
		}
	}
}

// PeakAt MUST NOT WANDER OUT OF THE BAND, whatever it is handed. An out-of-
// range cycle index is a caller bug, and the safe answer to a caller bug is
// a pressure inside the band, never one above the ceiling.
func TestAnOutOfRangeCycleStaysInsideTheBand(t *testing.T) {
	p, err := ProfileFor(ModeEngorgeClit)
	if err != nil {
		t.Fatalf("ProfileFor: %v", err)
	}
	for _, i := range []int{-5, -1, 99, 1000} {
		got := p.PeakAt(i)
		if got < p.FirstPeak || got > p.High {
			t.Errorf("PeakAt(%d) = %.1f, outside the band %.0f-%.0f", i, got, p.FirstPeak, p.High)
		}
	}
}

// WHAT A SUSTAINED MODE MAY DO, AND WHAT A CYCLE MAY DO, ARE NOT THE SAME.
//
// This test replaces an assertion of mine that compared ModeHold against the
// opening peak of the engorge cycle and failed. That comparison was wrong:
// a sustained mode and one phase of a cycle are not the same kind of thing,
// and there is no rule that "hold" must be gentler than every moment of
// every other mode.
//
// But the failure pointed at something real. Capillary perfusion pressure is
// 10-35 mmHg. A vacuum HELD above that range, indefinitely, opposes the
// inflow it is supposed to produce — that is the stasis mechanism. A vacuum
// that reaches the same number for 45 seconds and then releases fully does
// not, because the release is when blood comes back.
//
// So the ceiling depends on the shape: a steady mode stays at or below the
// top of the perfusion range, and a cycling mode may climb past it on the
// strength of its release. ModeHold's 35 is exactly at that top, which is
// where this test leaves it, and any steady mode raised above it fails here.
func TestASteadyModeStaysInsideThePerfusionRange(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		if !p.Steady() {
			continue
		}
		if p.High > PerfusionCeilingMmHg {
			t.Errorf("%s holds %.1f mmHg with no release; above %.1f a sustained vacuum opposes the inflow that engorgement is",
				m, p.High, PerfusionCeilingMmHg)
		}
	}
}

// A CYCLING MODE IS ALLOWED PAST IT, and should be — otherwise the release
// buys nothing and the cycle structure is decoration.
func TestACyclingModeIsAllowedPastThePerfusionRange(t *testing.T) {
	p, err := ProfileFor(ModeEngorgeClit)
	if err != nil {
		t.Fatalf("ProfileFor: %v", err)
	}
	if p.High <= PerfusionCeilingMmHg {
		t.Errorf("the clitoral cycle peaks at %.1f, inside the perfusion range; its full release is what earns it room above %.1f",
			p.High, PerfusionCeilingMmHg)
	}
}
