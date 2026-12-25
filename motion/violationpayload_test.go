package motion

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// consequenceDirectorPayload is the ConsequenceDirector's own payload struct,
// copied verbatim from its MessageMotionViolation handler in
// game/consequencedirector.go. If these field names drift apart, the
// director silently punishes with zero values — which is what it did.
type consequenceDirectorPayload struct {
	SessionID      string `json:"sessionId"`
	Severity       string `json:"severity"`
	ViolationCount int    `json:"violationCount"`
}

// THE DIRECTOR WAS BEING FED FIELDS THAT DO NOT EXIST.
//
// MotionJudge broadcast MessageMotionViolation with "count" and no session
// at all, while the ConsequenceDirector's handler unmarshals "sessionId" and
// "violationCount". Both missing fields decode to zero values, so every
// motion violation triggered a punishment whose context said session "" and
// violation number 0 — no error anywhere, because this is what JSON does
// with a name that is not there.
func TestAViolationCarriesTheFieldsTheDirectorReads(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	got := make(chan *core.AgentMessage, 4)
	const watcher = "consequence_director"
	bus.RegisterAgent(watcher)
	bus.RegisterAgentHandler(watcher, func(msg *core.AgentMessage) {
		if msg.Type == core.MessageMotionViolation {
			got <- msg
		}
	})
	bus.Subscribe(watcher, core.MessageMotionViolation)

	a := NewMotionJudgeAgent()
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	a.currentGameId = "game-7"
	a.currentSessionId = "session-42"
	a.violationCount = 3
	a.emitViolationDetected(MotionDetectionResult{
		PatternName: "lurch",
		Confidence:  0.9,
		IsViolation: true,
	}, SeverityHigh)

	select {
	case msg := <-got:
		var p consequenceDirectorPayload
		if err := msg.GetPayload(&p); err != nil {
			t.Fatalf("the director could not parse the payload at all: %v", err)
		}
		if p.SessionID != "session-42" {
			t.Errorf("sessionId reached the director as %q, want %q", p.SessionID, "session-42")
		}
		if p.ViolationCount != 3 {
			t.Errorf("violationCount reached the director as %d, want 3", p.ViolationCount)
		}
		if p.Severity != string(SeverityHigh) {
			t.Errorf("severity reached the director as %q, want %q", p.Severity, SeverityHigh)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no motion violation reached the director")
	}
}

// ONE VIOLATION IS ONE PUNISHMENT.
//
// A violation used to send MessageMotionViolation (which the director
// handles and punishes on) AND MessageConsequenceRequest (which nothing
// handled, so it was dropped). Wiring the second one up would have punished
// every violation twice; the redundant send is gone instead. This test
// fails if it comes back.
func TestAViolationAsksForAConsequenceOnlyOnce(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	t.Cleanup(bus.Stop)

	var mu struct {
		violations, requests int
	}
	done := make(chan struct{}, 8)
	const watcher = "consequence_director"
	bus.RegisterAgent(watcher)
	bus.RegisterAgentHandler(watcher, func(msg *core.AgentMessage) {
		switch msg.Type {
		case core.MessageMotionViolation:
			mu.violations++
			done <- struct{}{}
		case core.MessageConsequenceRequest:
			mu.requests++
			done <- struct{}{}
		}
	})
	bus.Subscribe(watcher, core.MessageMotionViolation)
	bus.Subscribe(watcher, core.MessageConsequenceRequest)

	a := NewMotionJudgeAgent()
	a.SetMessageBus(bus)
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	a.currentGameId = "game-7"
	a.currentSessionId = "session-42"

	a.onViolationDetected(MotionDetectionResult{
		PatternName: "lurch",
		Confidence:  0.9,
		IsViolation: true,
		Severity:    SeverityHigh,
	})

	<-done
	time.Sleep(150 * time.Millisecond) // let a second send, if any, land

	if mu.requests != 0 {
		t.Errorf("the redundant MessageConsequenceRequest send is back: %d sent", mu.requests)
	}
	if mu.violations != 1 {
		t.Errorf("one violation produced %d MessageMotionViolation sends, want 1", mu.violations)
	}
}
