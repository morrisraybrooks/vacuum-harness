// Package harness runs the AI chat loop that drives the machine. A user
// sets a plain-language goal in the chat window; the LLM agent plans and
// operates the machine turn by turn, emitting hardware Actions that an
// Executor carries out.
//
// v1 ships with a LogExecutor: every action is recorded, not physically
// performed. Real hardware is wired later behind the same interface; the
// loop above it does not change.
package harness

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// ActionType is a machine capability the agent can invoke.
type ActionType string

const (
	ActionSetIntensity ActionType = "set_intensity" // params: level 0..1
	ActionPulse        ActionType = "pulse"         // params: intensity 0..1, duration_ms
	ActionSetPattern   ActionType = "set_pattern"   // params: pattern
	ActionTens         ActionType = "tens"          // params: intensity 0..1, duration_ms
	ActionSpeak        ActionType = "speak"         // params: text
	ActionWait         ActionType = "wait"          // params: seconds
	ActionEndSession   ActionType = "end_session"
)

// Action is one machine operation the agent asked for.
type Action struct {
	Type   ActionType             `json:"type"`
	Params map[string]interface{} `json:"params,omitempty"`
}

// Result is what the executor reports back after running an action. The
// agent sees this on its next turn, so it can adapt.
type Result struct {
	Action Action    `json:"action"`
	OK     bool      `json:"ok"`
	Detail string    `json:"detail"`
	Live   bool      `json:"live"` // false = dry-run, nothing physical happened
	At     time.Time `json:"at"`
}

// Executor carries out actions. Implementations decide whether an action is
// physical (live hardware) or simulated (dry-run).
type Executor interface {
	Execute(a Action) Result
	// Live reports whether this executor drives real hardware.
	Live() bool
}

// LogExecutor is the default dry-run executor. It validates and records
// every action but performs nothing physical. It keeps a bounded in-memory
// log that the console can read.
type LogExecutor struct {
	mu  sync.Mutex
	log []Result
	max int
}

// NewLogExecutor returns a dry-run executor keeping the last max results.
func NewLogExecutor(max int) *LogExecutor {
	if max <= 0 {
		max = 500
	}
	return &LogExecutor{max: max}
}

// Live is always false for the dry-run executor.
func (e *LogExecutor) Live() bool { return false }

// Execute validates the action and records it without touching hardware.
func (e *LogExecutor) Execute(a Action) Result {
	r := Result{Action: a, OK: true, Live: false, At: time.Now()}
	r.Detail = describe(a)
	if err := validate(a); err != nil {
		r.OK = false
		r.Detail = err.Error()
	}
	e.mu.Lock()
	e.log = append(e.log, r)
	if len(e.log) > e.max {
		e.log = e.log[len(e.log)-e.max:]
	}
	e.mu.Unlock()
	return r
}

// Log returns a copy of the recorded results.
func (e *LogExecutor) Log() []Result {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Result, len(e.log))
	copy(out, e.log)
	return out
}

// describe renders an action as a short dry-run line for the console.
func describe(a Action) string {
	switch a.Type {
	case ActionSetIntensity:
		// A shell command carries its own chamber and its own units.
		if z, err := ZoneFor(str(a.Params, "zone")); err == nil && z == ZoneShell {
			return shellDryRunLine(a)
		}
		return fmt.Sprintf("[dry-run] set intensity -> %.2f", num(a.Params, "level"))
	case ActionPulse:
		return fmt.Sprintf("[dry-run] pulse %.2f for %.0fms", num(a.Params, "intensity"), num(a.Params, "duration_ms"))
	case ActionSetPattern:
		return fmt.Sprintf("[dry-run] pattern -> %s", str(a.Params, "pattern"))
	case ActionTens:
		return fmt.Sprintf("[dry-run] TENS %.2f for %.0fms", num(a.Params, "intensity"), num(a.Params, "duration_ms"))
	case ActionSpeak:
		return fmt.Sprintf("[dry-run] speak: %s", str(a.Params, "text"))
	case ActionWait:
		return fmt.Sprintf("[dry-run] wait %.0fs", num(a.Params, "seconds"))
	case ActionEndSession:
		return "[dry-run] end session"
	default:
		return "[dry-run] unknown action"
	}
}

// validate rejects actions that are malformed or out of the 0..1 band. This
// is shape-checking only. The SafetyGuardian is a separate layer and IS
// wired: GuardedExecutor wraps this executor, and every action the model
// asks for goes past the agent before it reaches here.
func validate(a Action) error {
	switch a.Type {
	case ActionSetIntensity, ActionPulse, ActionTens:
		if v := num(a.Params, "intensity"); a.Type != ActionSetIntensity && (v < 0 || v > 1) {
			return fmt.Errorf("intensity %.2f out of range 0..1", v)
		}
		if a.Type == ActionSetIntensity {
			if v := num(a.Params, "level"); v < 0 || v > 1 {
				return fmt.Errorf("level %.2f out of range 0..1", v)
			}
		}
		return nil
	case ActionSetPattern:
		if strings.TrimSpace(str(a.Params, "pattern")) == "" {
			return fmt.Errorf("set_pattern needs a pattern name")
		}
	case ActionSpeak:
		if strings.TrimSpace(str(a.Params, "text")) == "" {
			return fmt.Errorf("speak needs text")
		}
	case ActionWait, ActionEndSession:
		return nil
	default:
		return fmt.Errorf("unknown action type %q", a.Type)
	}
	return nil
}

func num(m map[string]interface{}, k string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return 0
}

func str(m map[string]interface{}, k string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}
