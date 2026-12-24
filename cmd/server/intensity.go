package main

import "sync"

// intensityLevel is the machine's current working level, as a 0..1 fraction.
//
// It exists because two things need it and neither had it.
//
// The consequence library's intensity_increase and intensity_decrease are
// RELATIVE changes, while ActuatorMachine.SetIntensity takes an absolute
// level. Without somewhere to hold the current value those consequences could
// not be applied at all: treating a relative value as an absolute one would
// silently change the meaning of the control that sets how hard the machine
// works.
//
// And the safety guardian's ceiling check for intensity_increase reads the
// current level and adds the requested delta to it. Nothing tracked that
// level, so it was wired to a function returning a hardcoded zero - which
// made the check compare "0 + delta" against the maximum every time, and the
// ceiling never bit however far the intensity had actually climbed.
type intensityLevel struct {
	mu    sync.Mutex
	level float64
}

func newIntensityLevel() *intensityLevel { return &intensityLevel{} }

func (l *intensityLevel) get() float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.level
}

// set stores an absolute level, clamped into 0..1, and returns what was
// stored. Clamping here is the last line: a level is a fraction of full
// output and there is no such thing as more than all of it, or less than off.
func (l *intensityLevel) set(v float64) float64 {
	if v < 0 {
		v = 0
	}
	if v > maxActionIntensity {
		v = maxActionIntensity
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = v
	return v
}

// reset drops the level to zero. Called when the machine is vented: a stale
// reading after an emergency stop would tell the guardian the machine is
// still working when it has in fact been shut off.
func (l *intensityLevel) reset() {
	l.mu.Lock()
	l.level = 0
	l.mu.Unlock()
}
