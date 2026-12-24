package gpio_test

import (
	"errors"
	"math"
	"testing"

	"github.com/morris/vacuum-agents/hardware/gpio"
)

func TestFakePWMClampsRange(t *testing.T) {
	for _, tc := range []struct {
		in, want float64
	}{
		{-1, 0}, {0, 0}, {0.5, 0.5}, {1, 1}, {2, 1},
		{math.NaN(), 0}, {math.Inf(1), 1}, {math.Inf(-1), 0},
	} {
		p := gpio.NewFakePWM()
		if err := p.SetDuty(tc.in); err != nil {
			t.Fatalf("SetDuty(%v) = %v, want nil", tc.in, err)
		}
		if got := p.Duty(); got != tc.want {
			t.Fatalf("SetDuty(%v) duty = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFakePWMCloseZeroesDuty(t *testing.T) {
	p := gpio.NewFakePWM()
	if err := p.SetDuty(0.8); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 0 {
		t.Fatalf("duty after Close = %v, want 0", p.Duty())
	}
	if !p.Closed() {
		t.Fatal("Closed() = false after Close")
	}
}

func TestFakePWMSetDutyAfterCloseErrors(t *testing.T) {
	p := gpio.NewFakePWM()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.SetDuty(0.5); err == nil {
		t.Fatal("SetDuty after Close = nil, want error")
	}
}

func TestFakePWMForcedError(t *testing.T) {
	p := gpio.NewFakePWM()
	p.SetDutyErr(errors.New("boom"))
	if err := p.SetDuty(0.5); err == nil {
		t.Fatal("SetDuty with forced error = nil, want error")
	}
	if p.Duty() != 0 {
		t.Fatalf("duty = %v after failed write, want 0", p.Duty())
	}
}
