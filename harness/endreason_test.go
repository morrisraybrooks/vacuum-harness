package harness

import (
	"context"
	"testing"
	"time"
)

// A HISTORY THAT CANNOT TELL YOU WHY A SESSION ENDED IS A LOG, NOT A
// RECORD. The one thing worth knowing afterwards is which nights you tapped
// out of, and at what level — and every end was being filed as "session
// finished", including a safeword.
func TestTheSessionRecordsHowItEnded(t *testing.T) {
	cases := []struct {
		name string
		end  func(s *Session)
		want string
	}{
		{"safeword", func(s *Session) {
			_, _ = s.Send(context.Background(), "red")
		}, EndSafeword},
		{"stop button", func(s *Session) {
			s.Stop("stopped from the console")
		}, EndStopButton},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewManager(nil, func() Executor { return &recExec{} }, "")
			s := m.Create("why did it end")
			tc.end(s)
			if !s.Done() {
				t.Fatal("the session did not end")
			}
			if got := s.EndReason(); got != tc.want {
				t.Errorf("EndReason() = %q, want %q", got, tc.want)
			}
		})
	}
}

// A CHOSEN SAFEWORD IS RECORDED AS A SAFEWORD, not as something else
// because it was not one of the four built-in words.
func TestAChosenSafewordIsRecordedAsASafeword(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	s := m.Create("why did it end")

	if _, err := s.Send(context.Background(), "my safeword is pineapple"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if _, err := s.Send(context.Background(), "pineapple"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got := s.EndReason(); got != EndSafeword {
		t.Errorf("EndReason() = %q, want %q", got, EndSafeword)
	}
	if got := s.EndWord(); got != "pineapple" {
		t.Errorf("EndWord() = %q, want pineapple", got)
	}
}

// A SESSION STILL RUNNING HAS NO END REASON, rather than a default that
// reads like one.
func TestARunningSessionHasNoEndReason(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	s := m.Create("still going")

	if got := s.EndReason(); got != "" {
		t.Errorf("a running session reports EndReason() = %q", got)
	}
}

// AND HOW LONG IT LASTED, which is the other half of "at what level did I
// tap out" — a safeword at four minutes and one at forty are different
// nights.
func TestTheSessionRecordsItsDuration(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	s := m.Create("how long")
	time.Sleep(20 * time.Millisecond)
	s.Stop("stopped from the console")

	if d := s.Duration(); d <= 0 {
		t.Errorf("Duration() = %v, want a positive span", d)
	}
}
