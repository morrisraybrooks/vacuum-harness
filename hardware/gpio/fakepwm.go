package gpio

import (
	"errors"
	"sync"
)

// FakePWM is an in-memory PWMLine for tests: no sysfs, no hardware.
//
// It exists so the pump amplitude path can be tested on a machine with no
// PWM peripheral, which is every machine this repo is developed on.
type FakePWM struct {
	mu     sync.Mutex
	duty   float64
	closed bool
	setErr error
}

// Compile-time check that FakePWM satisfies the seam.
var _ PWMLine = (*FakePWM)(nil)

// NewFakePWM returns a fake channel at duty 0.
func NewFakePWM() *FakePWM { return &FakePWM{} }

// SetDuty records the clamped duty, or returns the injected error.
func (p *FakePWM) SetDuty(fraction float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("gpio: PWM channel closed")
	}
	if p.setErr != nil {
		return p.setErr
	}
	p.duty = ClampDuty(fraction)
	return nil
}

// Duty reports the last duty successfully written.
func (p *FakePWM) Duty() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.duty
}

// Close zeroes the duty and marks the channel released.
func (p *FakePWM) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.duty = 0
	p.closed = true
	return nil
}

// Closed reports whether Close has been called.
func (p *FakePWM) Closed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// SetDutyErr makes every later SetDuty fail with err, so a caller's handling
// of a failed amplitude write can be tested. Pass nil to clear it.
func (p *FakePWM) SetDutyErr(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.setErr = err
}
