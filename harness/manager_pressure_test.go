package harness

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

func TestManagerGivesEverySessionTheSupervisor(t *testing.T) {
	sup := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	m.SetSupervisor(sup)

	s := m.CreateGame("goal", "")
	if s.sup != sup {
		t.Fatal("a session created after SetSupervisor has no supervisor")
	}
}

func TestManagerWithNoSupervisorLeavesSessionsUnsupervised(t *testing.T) {
	m := NewManager(nil, func() Executor { return &recExec{} }, "")
	if s := m.CreateGame("goal", ""); s.sup != nil {
		t.Fatal("a session has a supervisor the manager was never given")
	}
}
