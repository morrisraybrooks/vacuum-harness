package estop_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
)

// stubSafer counts how many times the safe state was entered.
type stubSafer struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (s *stubSafer) EnterFullVentState() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.err
}

func (s *stubSafer) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestTriggerEntersSafeStateAndLatches(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)

	if l.Latched() {
		t.Fatal("Latched() = true before any trigger")
	}
	if err := l.Trigger(estop.ReasonButton, "bench test"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if s.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times, want 1", s.Calls())
	}
	if !l.Latched() {
		t.Error("Latched() = false after Trigger")
	}
	reason, detail, at := l.Reason()
	if reason != estop.ReasonButton {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonButton)
	}
	if detail != "bench test" {
		t.Errorf("detail = %q, want %q", detail, "bench test")
	}
	if at.IsZero() {
		t.Error("Reason() time is zero")
	}
}

// TestTriggerIsIdempotentWhileLatched covers Review Focus 4. A second trigger
// must not re-run the vent sequence, and must not overwrite the first reason:
// the first cause is the one worth reporting.
func TestTriggerIsIdempotentWhileLatched(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)

	if err := l.Trigger(estop.ReasonButton, "first"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	first, _, firstAt := l.Reason()
	time.Sleep(2 * time.Millisecond)
	if err := l.Trigger(estop.ReasonOverPressure, "second"); err != nil {
		t.Fatalf("second Trigger: %v", err)
	}

	if s.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times, want 1", s.Calls())
	}
	gotReason, gotDetail, gotAt := l.Reason()
	if gotReason != first {
		t.Errorf("Reason() = %q after second trigger, want the first reason %q", gotReason, first)
	}
	if gotDetail != "first" {
		t.Errorf("detail = %q, want %q", gotDetail, "first")
	}
	if !gotAt.Equal(firstAt) {
		t.Error("Reason() time moved on the second trigger")
	}
	if !l.Latched() {
		t.Error("Latched() = false after two triggers")
	}
}

// TestTriggerConcurrentCallsDoNotDeadlock covers Review Focus 4 under load:
// the button watcher and the pressure monitor can trip in the same instant.
func TestTriggerConcurrentCallsDoNotDeadlock(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)

	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for i := 0; i < 50; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = l.Trigger(estop.ReasonButton, "concurrent")
			}()
		}
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent Trigger calls deadlocked")
	}

	if s.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times, want exactly 1", s.Calls())
	}
}

// TestTriggerReturnsSaferErrorAndStillLatches: a vent that failed is more
// reason to stay stopped, not less.
func TestTriggerReturnsSaferErrorAndStillLatches(t *testing.T) {
	boom := errors.New("solenoid fault")
	s := &stubSafer{err: boom}
	l := estop.NewLatch(s)

	err := l.Trigger(estop.ReasonOverPressure, "88 mmHg")
	if !errors.Is(err, boom) {
		t.Errorf("Trigger error = %v, want %v", err, boom)
	}
	if !l.Latched() {
		t.Error("Latched() = false after a failed vent; it must latch anyway")
	}
}

func TestResetRefusedWhenCheckFails(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)
	if err := l.Trigger(estop.ReasonButton, "held"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}

	stillHot := errors.New("button still held")
	if err := l.Reset(func() error { return stillHot }); !errors.Is(err, stillHot) {
		t.Errorf("Reset error = %v, want %v", err, stillHot)
	}
	if !l.Latched() {
		t.Error("Latched() = false after a refused reset")
	}
}

func TestResetClearsLatchWhenCheckPasses(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)
	if err := l.Trigger(estop.ReasonButton, "released"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if err := l.Reset(func() error { return nil }); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if l.Latched() {
		t.Error("Latched() = true after a successful reset")
	}

	// After a reset the next trigger must vent again.
	if err := l.Trigger(estop.ReasonButton, "again"); err != nil {
		t.Fatalf("Trigger after reset: %v", err)
	}
	if s.Calls() != 2 {
		t.Errorf("EnterFullVentState called %d times, want 2", s.Calls())
	}
}

func TestResetWhenNotLatchedIsAnError(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	if err := l.Reset(func() error { return nil }); err == nil {
		t.Error("Reset on an unlatched latch = nil error, want an error")
	}
}

func TestResetDoesNotRunCheckWhenNotLatched(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	called := false
	_ = l.Reset(func() error { called = true; return nil })
	if called {
		t.Error("Reset ran the condition check while not latched")
	}
}

func TestOnTriggerNotifies(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	var (
		mu     sync.Mutex
		seen   estop.Reason
		detail string
	)
	l.OnTrigger(func(r estop.Reason, d string) {
		mu.Lock()
		defer mu.Unlock()
		seen, detail = r, d
	})
	if err := l.Trigger(estop.ReasonSensorFault, "adc timeout"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if seen != estop.ReasonSensorFault || detail != "adc timeout" {
		t.Errorf("OnTrigger got (%q, %q), want (%q, %q)",
			seen, detail, estop.ReasonSensorFault, "adc timeout")
	}
}
