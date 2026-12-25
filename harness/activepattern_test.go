package harness

import (
	"fmt"
	"strings"
	"testing"
)

// THE OPERATOR HAS TO KNOW WHICH PRESET IS RUNNING, at the moment it chooses
// actions. Until now the preset reached the Planner as prose in the goal and
// nothing carried it to the Operator's own prompt, so the Operator saw a
// sentence about mmHg and had to invent the rest.
func TestAnActivePatternPutsItsPlaybookInTheOperatorPrompt(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	if strings.Contains(s.systemPrompt(), "round 1:") {
		t.Fatal("the prompt carries a cycle playbook before any preset was chosen")
	}
	if err := s.SetActivePattern(ModeEngorgeClit); err != nil {
		t.Fatalf("SetActivePattern: %v", err)
	}
	got := s.systemPrompt()
	if !strings.Contains(got, "round 1:") {
		t.Error("the Operator prompt has no playbook after a preset was set")
	}
	if !strings.Contains(got, string(ModeEngorgeClit)) {
		t.Error("the Operator prompt never names the active preset")
	}
	// The actual levels, not just the words.
	p, _ := ProfileFor(ModeEngorgeClit)
	if !strings.Contains(got, patternPlaybook(p)) {
		t.Error("the prompt does not carry the generated playbook verbatim")
	}
}

// AN UNKNOWN PRESET IS REFUSED AND CHANGES NOTHING. A caller that mistypes
// must not clear the preset that is running.
func TestSettingAnUnknownPatternIsRefusedAndKeepsTheCurrentOne(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	if err := s.SetActivePattern(ModeHold); err != nil {
		t.Fatalf("SetActivePattern: %v", err)
	}
	if err := s.SetActivePattern(Mode("throb")); err == nil {
		t.Fatal("an unknown preset was accepted")
	}
	if got := s.ActivePattern(); got != ModeHold {
		t.Errorf("ActivePattern = %q after a refused change, want %q", got, ModeHold)
	}
}

func TestSwitchingPresetsReplacesThePlaybook(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	_ = s.SetActivePattern(ModeEngorgeClit)
	_ = s.SetActivePattern(ModePulse)
	got := s.systemPrompt()
	if strings.Contains(got, "round 1:") {
		t.Error("the prompt still carries the cycle playbook after switching to pulse")
	}
	if !strings.Contains(got, string(ModePulse)) {
		t.Error("the prompt does not name the preset now running")
	}
}

// THE PRESET MUST NOT OUTLIVE THE SESSION. A stopped session that still
// advertises a running preset would have the Operator resume a cycle on a
// machine that has been vented.
func TestAStoppedSessionAdvertisesNoPattern(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	_ = s.SetActivePattern(ModeEngorgeClit)
	s.stopNow("stop button", false)
	if got := s.ActivePattern(); got != "" {
		t.Errorf("ActivePattern = %q after the session stopped, want empty", got)
	}
}

// THE OPERATOR MUST BE TOLD set_pattern IS INERT.
//
// This is the defect a live dry-run showed on 2026-12-25. set_pattern sits
// in the action list beside set_intensity and pulse, which do real things;
// on hardware it is ErrNotImplemented and in dry-run it is a log line. The
// Operator emitted it, concluded a pattern engine was now running
// engorge_clit underneath, and narrated a 45-second hold while its only
// other action was wait 2s. It was not lying. It was reading an action list
// where one verb silently does nothing.
func TestTheOperatorIsToldSetPatternDrivesNothing(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	got := flatten(s.systemPrompt())
	for _, want := range []string{
		"set_pattern DOES NOT RUN A PRESET",
		"there is no pattern engine underneath you",
		"YOU run it, with set_intensity and wait",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the Operator prompt does not contain %q", want)
		}
	}
}

// AND IT MUST BE TOLD WHAT ITS ONE PRESSURE VERB MEANS.
//
// set_intensity takes 0..1 and every preset is written in mmHg. The Operator
// was never given the relationship, so it could not have run a preset
// faithfully even if it had tried.
func TestTheOperatorIsTaughtTheIntensityScale(t *testing.T) {
	s := &Session{ID: "t", persona: "p", Goal: "g", exec: NewLogExecutor(50)}
	got := flatten(s.systemPrompt())
	// The figures come from the conversion, never hand-typed.
	for _, want := range []string{
		fmt.Sprintf("1.0 is %.0f mmHg", MaxZonePressureMmHg),
		fmt.Sprintf("0.50 is %.0f", IntensityToMmHg(0.50)),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the Operator prompt does not state %q", want)
		}
	}
	if !strings.Contains(got, "If you did not send it, it did not happen") {
		t.Error("the Operator is not told that narration is not an action")
	}
}

func flatten(s string) string { return strings.Join(strings.Fields(s), " ") }
