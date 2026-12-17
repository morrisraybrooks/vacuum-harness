package gpio_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/morris/vacuum-agents/hardware/gpio"
)

func TestFakeChipRecordsWriteOrder(t *testing.T) {
	c := gpio.NewFakeChip()
	a, err := c.RequestOutput(17, gpio.Low)
	if err != nil {
		t.Fatalf("RequestOutput(17): %v", err)
	}
	b, err := c.RequestOutput(27, gpio.Low)
	if err != nil {
		t.Fatalf("RequestOutput(27): %v", err)
	}
	if err := a.Set(gpio.High); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := b.Set(gpio.High); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := a.Set(gpio.Low); err != nil {
		t.Fatalf("Set: %v", err)
	}

	want := []gpio.Write{
		{Offset: 17, Level: gpio.High},
		{Offset: 27, Level: gpio.High},
		{Offset: 17, Level: gpio.Low},
	}
	got := c.Writes()
	if len(got) != len(want) {
		t.Fatalf("Writes() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Writes()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	if c.State(17) != gpio.Low {
		t.Errorf("State(17) = %v, want Low", c.State(17))
	}
	if c.State(27) != gpio.High {
		t.Errorf("State(27) = %v, want High", c.State(27))
	}
}

func TestFakeChipOutputInitialLevelIsRecorded(t *testing.T) {
	c := gpio.NewFakeChip()
	if _, err := c.RequestOutput(25, gpio.High); err != nil {
		t.Fatalf("RequestOutput: %v", err)
	}
	if c.State(25) != gpio.High {
		t.Errorf("State(25) = %v, want High", c.State(25))
	}
}

func TestFakeChipInputActiveLow(t *testing.T) {
	c := gpio.NewFakeChip()
	in, err := c.RequestInputActiveLowPullUp(21)
	if err != nil {
		t.Fatalf("RequestInputActiveLowPullUp: %v", err)
	}
	active, err := in.Active()
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if active {
		t.Error("Active() = true before SetInputActive, want false")
	}

	c.SetInputActive(21, true)
	active, err = in.Active()
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if !active {
		t.Error("Active() = false after SetInputActive(21, true), want true")
	}
}

func TestFakeChipReadErrorPropagates(t *testing.T) {
	c := gpio.NewFakeChip()
	in, err := c.RequestInputActiveLowPullUp(21)
	if err != nil {
		t.Fatalf("RequestInputActiveLowPullUp: %v", err)
	}
	boom := errors.New("line read failed")
	c.SetReadError(21, boom)

	if _, err := in.Active(); !errors.Is(err, boom) {
		t.Errorf("Active() error = %v, want %v", err, boom)
	}

	c.SetReadError(21, nil)
	if _, err := in.Active(); err != nil {
		t.Errorf("Active() after clearing error = %v, want nil", err)
	}
}

// TestFakeChipDoubleRequestFails encodes the libgpiod v2 rule that a line has
// exactly one owner. The spec's first anti-goal is two owners of one GPIO line.
func TestFakeChipDoubleRequestFails(t *testing.T) {
	c := gpio.NewFakeChip()
	if _, err := c.RequestOutput(17, gpio.Low); err != nil {
		t.Fatalf("first RequestOutput: %v", err)
	}
	if _, err := c.RequestOutput(17, gpio.Low); err == nil {
		t.Error("second RequestOutput(17) = nil error, want an error")
	}
	if _, err := c.RequestInputActiveLowPullUp(17); err == nil {
		t.Error("RequestInputActiveLowPullUp(17) after output request = nil error, want an error")
	}
}

func TestFakeChipCloseReleasesLine(t *testing.T) {
	c := gpio.NewFakeChip()
	l, err := c.RequestOutput(17, gpio.Low)
	if err != nil {
		t.Fatalf("RequestOutput: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := c.RequestOutput(17, gpio.Low); err != nil {
		t.Errorf("RequestOutput after Close = %v, want nil", err)
	}
}

func TestFakeChipSetAfterCloseFails(t *testing.T) {
	c := gpio.NewFakeChip()
	l, err := c.RequestOutput(17, gpio.Low)
	if err != nil {
		t.Fatalf("RequestOutput: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := l.Set(gpio.High); err == nil {
		t.Error("Set after Close = nil error, want an error")
	}
}

// TestFakeChipConcurrentUse exists because the button watcher and the reset
// handler read the same InputLine from different goroutines (ledger Ruling P1).
func TestFakeChipConcurrentUse(t *testing.T) {
	c := gpio.NewFakeChip()
	out, err := c.RequestOutput(17, gpio.Low)
	if err != nil {
		t.Fatalf("RequestOutput: %v", err)
	}
	in, err := c.RequestInputActiveLowPullUp(21)
	if err != nil {
		t.Fatalf("RequestInputActiveLowPullUp: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); _ = out.Set(gpio.High) }()
		go func() { defer wg.Done(); _, _ = in.Active() }()
		go func() { defer wg.Done(); c.SetInputActive(21, true) }()
	}
	wg.Wait()
	_ = c.Writes()
	_ = c.State(17)
}
