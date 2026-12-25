package harness

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Machine is the hardware seam the live executor drives. A concrete
// implementation (see package machine) maps these to GPIO/PWM. Keeping the
// interface here lets the harness build and test with no hardware present.
//
// Levels are 0..1. SafeState drives the machine to its vented/stimulation-off
// state. SetIntensity and Pulse drive pump amplitude through a hardware PWM
// channel and are implemented; Tens, SetPattern and Speak are not, and a real
// implementation returns ErrNotImplemented for them.
//
// The live implementation has never run on hardware: pump amplitude needs
// dtoverlay=pwm and a Raspberry Pi, neither of which exists on the machine
// this was written on.
type Machine interface {
	SetIntensity(level float64) error
	Pulse(intensity float64, d time.Duration) error
	Tens(intensity float64, d time.Duration) error
	SetPattern(name string) error
	Speak(text string) error
	SafeState() error
	Close() error
}

// ErrNotImplemented marks a Machine capability that has no hardware support
// yet. The executor turns it into a failed, non-live Result so the agent and
// the operator can see the action did not actually happen.
var ErrNotImplemented = errors.New("not implemented on hardware yet")

// HardwareExecutor runs actions against a real Machine. It is selected only
// when HARDWARE_LIVE is set and a Machine was successfully opened. It shares
// the dry-run validator (shape/range check). The SafetyGuardian wraps this
// layer: cmd/chat builds it inside a GuardedExecutor, live and dry-run
// alike, so nothing reaches the pump without the agent seeing it first.
type HardwareExecutor struct {
	mu  sync.Mutex
	m   Machine
	log []Result
	max int
}

// NewHardwareExecutor wraps a Machine. It does not take ownership timing:
// close the Machine when the process shuts down.
func NewHardwareExecutor(m Machine) *HardwareExecutor {
	return &HardwareExecutor{m: m, max: 500}
}

// Live reports true: this executor drives real hardware.
func (e *HardwareExecutor) Live() bool { return true }

// Execute validates the action, then performs it on the Machine.
func (e *HardwareExecutor) Execute(a Action) Result {
	r := Result{Action: a, Live: true, At: time.Now()}

	// Shape/range check first — never hand a malformed action to hardware.
	if err := validate(a); err != nil {
		r.OK = false
		r.Detail = err.Error()
		e.record(r)
		return r
	}

	var err error
	switch a.Type {
	case ActionSetIntensity:
		// THE SHELL HAS NO REGULATOR YET. The machine exposes valves
		// (SetOuterVacuumValve, SetOuterVentValve), not a setpoint, and
		// closing the loop from a pressure to those valves needs a bench.
		// Falling through to SetIntensity would drive the INSERT while the
		// Operator believed it had set the grip — the set_pattern trap, on
		// the subsystem that keeps the cup attached to a body. Refuse, and
		// say why, so it fails in the open.
		if z, zerr := ZoneFor(str(a.Params, "zone")); zerr == nil && z == ZoneShell {
			err = fmt.Errorf("no shell regulator on live hardware yet: the outer chamber has valves but no closed loop to a setpoint, so a shell pressure cannot be commanded: %w", ErrNotImplemented)
			break
		}
		err = e.m.SetIntensity(num(a.Params, "level"))
	case ActionPulse:
		err = e.m.Pulse(num(a.Params, "intensity"), msDur(a.Params, "duration_ms"))
	case ActionTens:
		err = e.m.Tens(num(a.Params, "intensity"), msDur(a.Params, "duration_ms"))
	case ActionSetPattern:
		err = e.m.SetPattern(str(a.Params, "pattern"))
	case ActionSpeak:
		err = e.m.Speak(str(a.Params, "text"))
	case ActionWait:
		time.Sleep(secDur(a.Params, "seconds"))
	case ActionEndSession:
		// Always leave the machine in its safe state when a session ends.
		err = e.m.SafeState()
	default:
		err = fmt.Errorf("unknown action %q", a.Type)
	}

	if err != nil {
		r.OK = false
		r.Detail = fmt.Sprintf("%s: %v", a.Type, err)
	} else {
		r.OK = true
		r.Detail = fmt.Sprintf("[LIVE] %s", describe(a)[len("[dry-run] "):])
	}
	e.record(r)
	return r
}

// SafeState forces the machine to its vented/stop state. Call it on shutdown.
func (e *HardwareExecutor) SafeState() error { return e.m.SafeState() }

func (e *HardwareExecutor) record(r Result) {
	e.mu.Lock()
	e.log = append(e.log, r)
	if len(e.log) > e.max {
		e.log = e.log[len(e.log)-e.max:]
	}
	e.mu.Unlock()
}

// Log returns a copy of the recorded results.
func (e *HardwareExecutor) Log() []Result {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Result, len(e.log))
	copy(out, e.log)
	return out
}

func msDur(m map[string]interface{}, k string) time.Duration {
	return time.Duration(num(m, k)) * time.Millisecond
}

func secDur(m map[string]interface{}, k string) time.Duration {
	return time.Duration(num(m, k) * float64(time.Second))
}
