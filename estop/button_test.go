package estop_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

const pollFast = time.Millisecond

func newButton(t *testing.T) (*gpio.FakeChip, gpio.InputLine, *stubSafer, *estop.Latch) {
	t.Helper()
	c := gpio.NewFakeChip()
	in, err := c.RequestInputActiveLowPullUp(estop.PinButton)
	if err != nil {
		t.Fatalf("RequestInputActiveLowPullUp: %v", err)
	}
	s := &stubSafer{}
	return c, in, s, estop.NewLatch(s)
}

// waitFor polls cond until it holds or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestButtonPressTriggersOnRisingEdge(t *testing.T) {
	c, in, s, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetInputActive(estop.PinButton, true)
	waitFor(t, "the latch to trip", l.Latched)

	if s.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times, want 1", s.Calls())
	}
	reason, _, _ := l.Reason()
	if reason != estop.ReasonButton {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonButton)
	}
}

func TestButtonHeldDoesNotRetrigger(t *testing.T) {
	c, in, s, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetInputActive(estop.PinButton, true)
	waitFor(t, "the latch to trip", l.Latched)
	time.Sleep(50 * time.Millisecond) // many more polls while still held

	if s.Calls() != 1 {
		t.Errorf("EnterFullVentState called %d times while held, want 1", s.Calls())
	}
}

// TestButtonReadErrorDoesNotLoseASubsequentPress covers Review Focus 3. A
// failed read must not be recorded as "not pressed": if it were, a press that
// began during the error would show no rising edge and be lost forever.
func TestButtonReadErrorDoesNotLoseASubsequentPress(t *testing.T) {
	c, in, _, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetReadError(estop.PinButton, errors.New("transient line error"))
	time.Sleep(10 * time.Millisecond)
	c.SetReadError(estop.PinButton, nil)
	c.SetInputActive(estop.PinButton, true)

	waitFor(t, "the press after a read error to trip the latch", l.Latched)
}

// TestButtonSustainedReadErrorsTriggerSensorFault covers Review Focus 3: a
// button we cannot read is not a button we can trust.
func TestButtonSustainedReadErrorsTriggerSensorFault(t *testing.T) {
	c, in, _, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetReadError(estop.PinButton, errors.New("line gone"))
	waitFor(t, "sustained read errors to trip the latch", l.Latched)

	reason, _, _ := l.Reason()
	if reason != estop.ReasonSensorFault {
		t.Errorf("Reason() = %q, want %q", reason, estop.ReasonSensorFault)
	}
	if w.Errors() < limits.MaxConsecutiveErrors {
		t.Errorf("Errors() = %d, want at least %d", w.Errors(), limits.MaxConsecutiveErrors)
	}
}

func TestButtonSingleReadErrorDoesNotTrigger(t *testing.T) {
	c, in, _, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, 20*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetReadError(estop.PinButton, errors.New("one blip"))
	time.Sleep(25 * time.Millisecond)
	c.SetReadError(estop.PinButton, nil)
	time.Sleep(60 * time.Millisecond)

	if l.Latched() {
		t.Error("a single read error tripped the latch")
	}
}

func TestButtonErrorCountResetsOnGoodRead(t *testing.T) {
	c, in, _, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	c.SetReadError(estop.PinButton, errors.New("blip"))
	time.Sleep(2 * time.Millisecond)
	c.SetReadError(estop.PinButton, nil)
	waitFor(t, "the error count to clear", func() bool { return w.Errors() == 0 })

	if l.Latched() {
		t.Error("latch tripped despite errors clearing")
	}
}

func TestButtonWatcherStopsOnContextCancel(t *testing.T) {
	_, in, _, l := newButton(t)
	w := estop.NewButtonWatcher(in, l, pollFast)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Run returned %v, want nil or context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancel")
	}
}
