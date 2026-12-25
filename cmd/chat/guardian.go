package main

import (
	"fmt"
	"sync/atomic"

	"github.com/morris/vacuum-agents/harness"
	"github.com/morris/vacuum-agents/safety"
)

// guardianVetoer adapts the SafetyGuardian onto the small authority the
// harness asks for.
//
// THE NAMES ARE THE WHOLE JOB. VetAction branches on three action names —
// "tens_shock", "intensity_increase" and "denial_extension" — and the
// harness emits "tens", "pulse" and "set_intensity". Handing it the
// harness's own names would fall through every branch and approve
// everything, which is worse than no guardian: the path would report itself
// guarded while checking nothing. The translation below is what makes the
// wiring real, and cmd/chat's tests drive the actual agent to prove it.
type guardianVetoer struct {
	g     *safety.SafetyGuardianAgent
	level func() float64
	seq   atomic.Uint64
}

// newGuardianVetoer builds the adapter. level reports the intensity standing
// now, which the guardian needs because its intensity rule is about an
// increase rather than an absolute level.
func newGuardianVetoer(g *safety.SafetyGuardianAgent, level func() float64) *guardianVetoer {
	if level == nil {
		level = func() float64 { return 0 }
	}
	return &guardianVetoer{g: g, level: level}
}

// VetAction puts one action to the guardian.
//
// EVERY action goes through, including ones it has no specific rule for: the
// emergency stop is checked before any of the action branches, so an action
// that skipped the call would also skip the stop.
func (v *guardianVetoer) VetAction(ask harness.VetoAsk) (bool, string) {
	req := safety.VetoRequest{
		RequestID: fmt.Sprintf("chat-%d", v.seq.Add(1)),
		AgentID:   "chat_session",
		Action:    ask.Action,
		Intensity: ask.Intensity,
		Reason:    "chat session action",
	}

	switch ask.Action {
	case string(harness.ActionTens):
		// Amplitude and duration are both ruled on by name.
		req.Action = "tens_shock"
		req.DurationMs = ask.DurationMs

	case string(harness.ActionPulse), string(harness.ActionSetIntensity):
		// The harness commands an absolute level; the guardian's rule adds
		// the number to the level standing now. Send the difference, so a
		// rise from 0.60 to 0.70 is the 0.10 increase it actually is and
		// not a second 0.70 stacked on top.
		req.Action = "intensity_increase"
		req.Intensity = ask.Intensity - v.level()
		req.DurationMs = ask.DurationMs
	}

	resp := v.g.VetAction(req)
	return resp.Vetoed, resp.Reason
}
