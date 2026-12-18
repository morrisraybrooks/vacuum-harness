package harness

import (
	"testing"
	"time"
)

// fakeMachine records calls and lets stimulation fail like real hardware.
type fakeMachine struct {
	intensity  float64
	safeStates int
	notImpl    bool
}

func (f *fakeMachine) SetIntensity(l float64) error {
	if f.notImpl {
		return ErrNotImplemented
	}
	f.intensity = l
	return nil
}
func (f *fakeMachine) Pulse(i float64, d time.Duration) error {
	if f.notImpl {
		return ErrNotImplemented
	}
	return nil
}
func (f *fakeMachine) Tens(i float64, d time.Duration) error {
	if f.notImpl {
		return ErrNotImplemented
	}
	return nil
}
func (f *fakeMachine) SetPattern(n string) error { return nil }
func (f *fakeMachine) Speak(t string) error      { return nil }
func (f *fakeMachine) SafeState() error          { f.safeStates++; return nil }
func (f *fakeMachine) Close() error              { return nil }

func TestHardwareExecutor_LiveAndDrives(t *testing.T) {
	f := &fakeMachine{}
	e := NewHardwareExecutor(f)
	if !e.Live() {
		t.Fatal("hardware executor must be live")
	}
	r := e.Execute(Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.4}})
	if !r.OK || !r.Live || f.intensity != 0.4 {
		t.Fatalf("set_intensity should drive machine, got %+v intensity=%v", r, f.intensity)
	}
}

func TestHardwareExecutor_RejectsOutOfRangeBeforeHardware(t *testing.T) {
	f := &fakeMachine{}
	e := NewHardwareExecutor(f)
	r := e.Execute(Action{Type: ActionTens, Params: map[string]interface{}{"intensity": 9.0, "duration_ms": 100}})
	if r.OK {
		t.Fatal("out-of-range tens must be rejected before touching hardware")
	}
}

func TestHardwareExecutor_NotImplementedSurfacesAsFailure(t *testing.T) {
	f := &fakeMachine{notImpl: true}
	e := NewHardwareExecutor(f)
	r := e.Execute(Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.3}})
	if r.OK {
		t.Fatal("unimplemented hardware capability must report OK=false")
	}
}

func TestHardwareExecutor_EndSessionEntersSafeState(t *testing.T) {
	f := &fakeMachine{}
	e := NewHardwareExecutor(f)
	e.Execute(Action{Type: ActionEndSession})
	if f.safeStates != 1 {
		t.Fatalf("end_session must enter safe state once, got %d", f.safeStates)
	}
}
