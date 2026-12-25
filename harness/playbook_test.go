package harness

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// THE AGENTS WORK IN 0..1 AND THE PROFILES ARE IN mmHg, and until now
// nothing connected the two. IntensityToMmHg existed; its inverse did not,
// so an Operator handed "20→50 mmHg · 4 cycles" had no defined way to turn
// that into the set_intensity values it is actually allowed to emit. It
// guessed, or it emitted set_pattern and assumed something else would run.
func TestTheConversionRoundTrips(t *testing.T) {
	for _, mmHg := range []float64{0, 10, 20, 35, 50, 70} {
		i := MmHgToIntensity(mmHg)
		back := IntensityToMmHg(i)
		if math.Abs(back-mmHg) > 0.001 {
			t.Errorf("MmHgToIntensity(%.1f) = %.4f, which converts back to %.4f", mmHg, i, back)
		}
	}
}

// IT MUST NOT INVENT HEADROOM. Anything at or above the ceiling is 1.0, and
// nothing is ever negative: a caller asking for an impossible pressure gets
// the top of the scale, not a number above it.
func TestTheConversionStaysOnTheScale(t *testing.T) {
	for _, tc := range []struct{ mmHg, want float64 }{
		{-10, 0}, {0, 0}, {MaxZonePressureMmHg, 1}, {MaxZonePressureMmHg + 50, 1},
	} {
		if got := MmHgToIntensity(tc.mmHg); got != tc.want {
			t.Errorf("MmHgToIntensity(%.1f) = %.4f, want %.4f", tc.mmHg, got, tc.want)
		}
	}
	if got := MmHgToIntensity(math.NaN()); got != 0 {
		t.Errorf("MmHgToIntensity(NaN) = %.4f, want 0; NaN compares false against every bound", got)
	}
}

// THE PLAYBOOK IS THE PRESET WRITTEN AS ACTIONS THE OPERATOR MAY ACTUALLY
// EMIT. Not mmHg, which it cannot send, and not prose it has to interpret:
// set_intensity levels and wait seconds, the verbs it already has.
func TestThePlaybookSpeaksInActionsTheOperatorHas(t *testing.T) {
	p, err := ProfileFor(ModeEngorgeClit)
	if err != nil {
		t.Fatalf("ProfileFor: %v", err)
	}
	b := patternPlaybook(p)
	for _, want := range []string{"set_intensity", "wait"} {
		if !strings.Contains(b, want) {
			t.Errorf("the playbook never mentions %q, so it does not say how to run the preset", want)
		}
	}
	// The hold and the rest, in seconds, as wait takes them.
	for _, want := range []string{
		fmt.Sprintf("wait %.0f", p.DwellSec),
		fmt.Sprintf("wait %.0f", p.RestSec),
	} {
		if !strings.Contains(b, want) {
			t.Errorf("the playbook does not contain %q", want)
		}
	}
	// Every round's peak, as an intensity.
	for i := 0; i < p.Cycles; i++ {
		lvl := fmt.Sprintf("%.2f", MmHgToIntensity(p.PeakAt(i)))
		if !strings.Contains(b, lvl) {
			t.Errorf("the playbook omits round %d's level %s", i+1, lvl)
		}
	}
}

// A FULL RELEASE IS AN ACTION, NOT AN ADJECTIVE. The release is the part
// that does the work, so the playbook has to show the level it returns to.
func TestThePlaybookShowsTheReleaseLevel(t *testing.T) {
	for _, m := range []Mode{ModeEngorgeClit, ModeEngorgeLabia} {
		p, _ := ProfileFor(m)
		b := patternPlaybook(p)
		want := fmt.Sprintf("set_intensity %.2f", MmHgToIntensity(p.Low))
		if !strings.Contains(b, want) {
			t.Errorf("%s playbook never returns to %q between holds", m, want)
		}
	}
}

// A STEADY PRESET GETS A PLAYBOOK TOO, and it must not pretend to cycle.
func TestASteadyPresetGetsAStraightInstruction(t *testing.T) {
	p, _ := ProfileFor(ModeHold)
	b := patternPlaybook(p)
	if strings.Contains(strings.ToLower(b), "round") {
		t.Errorf("the hold playbook talks about rounds: %q", b)
	}
	if !strings.Contains(b, fmt.Sprintf("set_intensity %.2f", MmHgToIntensity(p.High))) {
		t.Errorf("the hold playbook does not give its level: %q", b)
	}
}

// THE CAP STILL BINDS, AND THE PLAYBOOK SAYS SO. A preset is fitted to
// whatever ceiling is in force (decision 2); a playbook that reads like a
// script to follow regardless would be telling the Operator to ignore it.
func TestThePlaybookDefersToTheCap(t *testing.T) {
	// A probe deleting "Whatever cap is in force still binds" did not break
	// this test, because it looked for the WORD "cap" or "ceiling" and the
	// trailer contains both in different sentences. A keyword search cannot
	// tell an instruction from a mention. These are the clauses that
	// actually tell the Operator the cap wins, so these are what is pinned.
	for _, m := range AllModes() {
		p, _ := ProfileFor(m)
		got := patternPlaybook(p)
		for _, want := range []string{
			"Whatever cap is in force still binds",
			"run the ceiling for that",
			"Stop the preset the moment she asks",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s playbook is missing %q, so it reads as a script to follow regardless", m, want)
			}
		}
	}
}

// EVERY PRESET MUST PRODUCE A USABLE PLAYBOOK, not just the two I had in
// mind while writing it.
func TestEveryPresetHasAPlaybook(t *testing.T) {
	for _, m := range AllModes() {
		p, err := ProfileFor(m)
		if err != nil {
			t.Fatalf("ProfileFor(%q): %v", m, err)
		}
		b := patternPlaybook(p)
		if len(strings.TrimSpace(b)) < 40 {
			t.Errorf("%s playbook is too short to instruct anyone: %q", m, b)
		}
		if !strings.Contains(b, string(m)) {
			t.Errorf("%s playbook never names the preset", m)
		}
		if !strings.Contains(b, string(p.Zone)) {
			t.Errorf("%s playbook never names the chamber it drives", m)
		}
	}
}

// A PRESET IS LONGER THAN A TURN, AND THE PLAYBOOK HAS TO SAY SO.
//
// Found by running it. engorge_clit is 4 x (45s + 25s) = 280s and a turn is
// capped at TurnBudgetSeconds. The Operator read the playbook, said "Round 1:
// 45 seconds at 20 mmHg", and then emitted wait 1s — because four rounds of
// waits in one reply would hang the request until it timed out. It was right
// to avoid that and had nowhere to put the rounds instead.
//
// One round fits; two do not. So the unit is one round per turn.
func TestThePlaybookPacesThePresetAgainstTheTurnBudget(t *testing.T) {
	p, _ := ProfileFor(ModeEngorgeClit)
	round := p.DwellSec + p.RestSec
	if round >= TurnBudgetSeconds {
		t.Fatalf("one round is %.0fs against a %.0fs turn budget; the advice below would not fit either",
			round, TurnBudgetSeconds)
	}
	if 2*round <= TurnBudgetSeconds {
		t.Fatalf("two rounds fit in a turn (%.0fs of %.0fs); one-round-per-turn is no longer the right unit",
			2*round, TurnBudgetSeconds)
	}
	b := patternPlaybook(p)
	for _, want := range []string{"ONE round per turn", "done"} {
		if !strings.Contains(b, want) {
			t.Errorf("the playbook does not contain %q, so nothing tells the Operator how to span turns", want)
		}
	}
	if !strings.Contains(b, fmt.Sprintf("%.0f seconds", round)) {
		t.Errorf("the playbook does not state a round's real length (%.0fs)", round)
	}
}

// AND A PRESET THAT FITS MUST NOT BE TOLD TO SPREAD ITSELF. A steady hold
// has no rounds to pace.
func TestASteadyPresetIsNotToldToSpanTurns(t *testing.T) {
	p, _ := ProfileFor(ModeHold)
	if strings.Contains(patternPlaybook(p), "ONE round per turn") {
		t.Error("the hold playbook tells the Operator to pace rounds it does not have")
	}
}
