package harness

import (
	"context"
	"strings"
	"testing"
)

// FIX 1: NAMING A SAFEWORD MUST NOT SWALLOW THE REST OF THE MESSAGE.
//
// "0.8 is my limit, twenty minutes, safeword is pineapple, begin" set the
// safeword and threw everything else away. A person setting up a session
// says it all in one breath; losing the numbers means saying it twice.
func TestASafewordDeclarationKeepsTheRestOfTheMessage(t *testing.T) {
	cases := []struct{ in, wantWord, wantRest string }{
		{"0.8 is my limit, twenty minutes, safeword is pineapple. Begin.",
			"pineapple", "0.8 is my limit, twenty minutes. Begin."},
		{"my safeword is pineapple", "pineapple", ""},
		{"safeword is pineapple, now take me up hard",
			"pineapple", "now take me up hard"},
	}
	for _, tc := range cases {
		if got := safewordInDeclaration(tc.in); got != tc.wantWord {
			t.Errorf("safewordInDeclaration(%q) = %q, want %q", tc.in, got, tc.wantWord)
		}
		got := withoutSafewordDeclaration(tc.in)
		// Content, not punctuation: what matters is that every instruction
		// survives and the safeword does not.
		for _, w := range strings.Fields(tc.wantRest) {
			w = strings.Trim(strings.ToLower(w), ".,;:")
			if w == "" {
				continue
			}
			if !strings.Contains(strings.ToLower(got), w) {
				t.Errorf("withoutSafewordDeclaration(%q) lost %q\n got %q", tc.in, w, got)
			}
		}
		// The word itself must never survive into the remainder, or the
		// machine would be handed its own safeword as an instruction.
		if tc.wantWord != "" && strings.Contains(strings.ToLower(got), tc.wantWord) {
			t.Errorf("the safeword survived into the remainder: %q", got)
		}
	}
}

// A DECLARATION ON ITS OWN still answers without consulting a model, which
// is what makes it safe to do before the stop scan.
func TestADeclarationAloneNeedsNoModel(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	s := m.Create("set it up")

	turn, err := s.Send(context.Background(), "my safeword is pineapple")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if s.Safeword() != "pineapple" || s.Done() {
		t.Fatalf("safeword=%q done=%v", s.Safeword(), s.Done())
	}
	if !strings.Contains(strings.ToLower(turn.Text), "pineapple") {
		t.Errorf("no confirmation: %q", turn.Text)
	}
}

// FIX 2: A SAFETY STOP IS NOT "FINISHED".
//
// The Monitor halting a session because the continuous-draw limit was
// reached is the most interesting ending to be able to look back on, and it
// was being filed under the same word as an arc running out.
func TestAMonitorStopIsRecordedAsAFault(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	s := m.Create("why did it end")

	s.endedByMonitor("continuous draw reached 3m43s at 0.85 intensity")

	if got := s.EndReason(); got != EndFault {
		t.Errorf("EndReason() = %q, want %q", got, EndFault)
	}
	if !strings.Contains(s.EndDetail(), "continuous draw") {
		t.Errorf("EndDetail() lost the reason: %q", s.EndDetail())
	}
}

// FIX 3: THE PLANNER MUST KNOW THE LIMIT IT CANNOT CROSS.
//
// It wrote "keep intensity at or near 0.9 until the user counts two", an
// arc the Monitor was always going to refuse, and burned four minutes
// building toward a second orgasm it could never reach. Two halves of one
// system disagreeing about a number is worse than either rule alone.
func TestThePlannerIsToldTheContinuousDrawLimit(t *testing.T) {
	prompt := plannerSystemPrompt("two finishes on command", Plan{}, Progress{})

	low := strings.ToLower(prompt)
	if !strings.Contains(low, "must rest") {
		t.Error("the planner is not told the machine must rest")
	}
	if !strings.Contains(low, "300 seconds") {
		t.Errorf("the planner is not told the %v second limit in words", maxContinuousSec)
	}
	if !strings.Contains(low, "stops the session") {
		t.Error("the planner is not told what happens if it ignores the limit")
	}
}
