package harness

import (
	"fmt"
	"strings"
	"testing"
)

// flat collapses whitespace so a prose assertion is not defeated by a line
// wrap. The briefing is hard-wrapped for readability in a prompt, so
// "not a\nsensation control" would fail a naive Contains for "not a
// sensation" — which it did, on the first run of this file.
func flat(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

func TestTheBriefingTeachesBothZones(t *testing.T) {
	b := flat(shellBriefing())
	for _, want := range []string{"shell", "insert", "grip", "detach", "tank"} {
		if !strings.Contains(b, want) {
			t.Errorf("the briefing never mentions %q", want)
		}
	}
}

// PINNED TO THE CONSTANTS, not to literals. A hand-written 180 in two prompts
// went stale when maxContinuousSec became 300 and cost four playthroughs.
func TestTheBriefingStatesTheBandFromTheConstants(t *testing.T) {
	b := flat(shellBriefing())

	// THE WHOLE PHRASE, not the digits. The first version of this test
	// asserted only that "10" and "50" appeared SOMEWHERE in the briefing.
	// A probe replacing the band line with a stale literal 30 still passed,
	// because "10" also appears in the sentence about the floor. Asserting
	// the phrase is what actually pins the band to the constants.
	wantBand := flat(fmt.Sprintf("anywhere between %.0f and %.0f mmHg",
		ShellFloorMmHg, ShellCeilingMmHg))
	if !strings.Contains(b, wantBand) {
		t.Errorf("the briefing does not state the band as %q; a stale literal would pass a digit check", wantBand)
	}

	wantFloor := flat(fmt.Sprintf("cannot go below %.0f while the insert is engaged", ShellFloorMmHg))
	if !strings.Contains(b, wantFloor) {
		t.Errorf("the briefing does not state the floor as %q", wantFloor)
	}

	wantDeadline := flat(fmt.Sprintf("go quiet for %.0f seconds", OperatorSilenceDeadline.Seconds()))
	if !strings.Contains(b, wantDeadline) {
		t.Errorf("the briefing does not state the deadline as %q", wantDeadline)
	}

	wantHz := flat(fmt.Sprintf("between %.0f and %.0f hz", MinPulseHzForModes, MaxPulseHzForModes))
	if !strings.Contains(b, wantHz) {
		t.Errorf("the briefing does not state the pulse range as %q", wantHz)
	}
}

func TestTheBriefingSaysTheShellIsGripNotSensation(t *testing.T) {
	b := flat(shellBriefing())
	if !strings.Contains(b, "not a sensation") && !strings.Contains(b, "not sensation") {
		t.Error("the briefing never says the shell is grip rather than sensation")
	}
}

func TestTheBriefingWarnsAgainstRemovalUnderVacuum(t *testing.T) {
	b := flat(shellBriefing())
	if !strings.Contains(b, "vent") {
		t.Error("the briefing never mentions venting before removal")
	}
}

// RULING 2026-12-25: the plan named operatorPromptFor(game, goal), which does
// not exist. The Operator's prompt is the method (*Session).systemPrompt();
// the Planner has TWO prompts, plannerSystemPrompt for planning a phase and
// a separate one built inside Converse for the planning-stage conversation.
// All four are covered here, the fourth via an extraction done in this task.
func TestEveryPromptCarriesTheBriefing(t *testing.T) {
	g, _ := GameByKey("free")
	s := NewGameSession("t", "play with me", g, nil, NewLogExecutor(40), "")
	prompts := map[string]string{
		"planner (phase)":    plannerSystemPrompt("play with me", Plan{}, Progress{}),
		"planner (converse)": plannerConversePrompt(defaultPersona, "play with me", "", 1.0),
		"monitor":            monitorSystemPrompt(),
		"operator":           s.systemPrompt(),
	}
	for who, p := range prompts {
		if !strings.Contains(p, shellBriefing()) {
			t.Errorf("the %s prompt does not carry the shell briefing", who)
		}
	}
}

// THE BRIEFING MUST NOT BE SILENTLY EMPTY. A prompt "containing" an empty
// string passes trivially, so this is the floor under the test above.
func TestTheBriefingIsNotEmpty(t *testing.T) {
	if len(strings.TrimSpace(shellBriefing())) < 200 {
		t.Errorf("the briefing is %d chars; an empty briefing passes every Contains check",
			len(shellBriefing()))
	}
}
