package harness

import (
	"fmt"
	"log"
	"time"
)

// VetoAsk is what the guard puts to a Vetoer before an action runs: which
// action, how hard, and for how long. A guardian asked only for the action's
// name cannot rule on anything, so the numbers travel with it.
type VetoAsk struct {
	Action     string
	Intensity  float64
	DurationMs int
}

// Vetoer is the safety authority the chat path defers to. It is stated here,
// as the little the harness actually needs, so this package keeps building
// and testing with no hardware and no agent framework present; the real
// SafetyGuardian is adapted onto it by the command that wires the two
// together.
type Vetoer interface {
	// VetAction reports whether the action is refused, and why.
	VetAction(ask VetoAsk) (vetoed bool, reason string)
}

// GuardedExecutor runs every action past a Vetoer before the executor
// underneath sees it.
//
// THE CHAT PATH NEVER HAD THE GUARDIAN. Two comments in this package used
// to promise it — "not the SafetyGuardian (wired later)" in executor.go and
// "the SafetyGuardian will wrap this layer later" in executor_hw.go — and
// later never came. Both now describe this file instead, so the quotes are
// history: do not go looking for them. Everything protecting a chat session
// was the harness's own work: the goal gate, the duration caps, the ramp
// limiter, the pressure supervisor. The guardian agent was not in the path
// at all, which mattered most exactly where the harness's own ceilings do
// the least: Free Play
// allows 1.00, so the ramp limiter's step size was the only thing between
// the model and the pump, and a live session climbed from 0 to 0.95 in six
// steps inside one turn.
type GuardedExecutor struct {
	inner Executor
	v     Vetoer
}

// NewGuardedExecutor wraps exec. A nil Vetoer leaves behaviour unchanged, so
// a dry run with nothing wired is exactly what it was before.
func NewGuardedExecutor(exec Executor, v Vetoer) *GuardedExecutor {
	return &GuardedExecutor{inner: exec, v: v}
}

func (g *GuardedExecutor) Live() bool { return g.inner.Live() }

// comingDown reports actions that only ever reduce what the machine is
// doing.
//
// These are never put to the guardian. A veto that can refuse SafeState, or
// refuse setting the level to zero, turns the safety device into the thing
// holding the machine up — the failure the goal gate had to be taught twice.
// Whatever any authority says, going down is allowed.
func comingDown(a Action) bool {
	switch a.Type {
	case ActionEndSession:
		return true
	case ActionSetIntensity:
		return num(a.Params, "level") <= 0
	default:
		return false
	}
}

// Execute asks the Vetoer, then runs the action if it is allowed.
func (g *GuardedExecutor) Execute(a Action) Result {
	if g.v == nil || comingDown(a) {
		return g.inner.Execute(a)
	}

	level := num(a.Params, "intensity")
	if a.Type == ActionSetIntensity {
		level = num(a.Params, "level")
	}

	vetoed, reason := g.v.VetAction(VetoAsk{
		Action:     string(a.Type),
		Intensity:  level,
		DurationMs: int(num(a.Params, "duration_ms")),
	})
	if !vetoed {
		return g.inner.Execute(a)
	}

	if reason == "" {
		reason = "refused by the safety guardian"
	}
	log.Printf("safety guardian refused %s at %.2f: %s", a.Type, level, reason)
	return Result{
		Action: a,
		OK:     false,
		Live:   g.inner.Live(),
		Detail: fmt.Sprintf("refused by the safety guardian: %s", reason),
		At:     time.Now(),
	}
}
