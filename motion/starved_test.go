package motion

import (
	"testing"

	"github.com/morris/vacuum-agents/core"
)

// The motion judge is the worst of the three: SetMotionDataCallback is called
// NOWHERE, not even in a test, so getMotionDataFunc is permanently nil and
// its polling loop is a no-op. Its only other input is MessageMotionData,
// which nothing in the codebase publishes. It cannot receive anything.
func TestAMotionJudgeWithNoDataSourceSaysSo(t *testing.T) {
	a := NewMotionJudgeAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	if a.SensorsWired() {
		t.Error("a judge with no data callback claims to have one")
	}

	a.SetMotionDataCallback(func() (MotionData, error) { return MotionData{}, nil })

	if !a.SensorsWired() {
		t.Error("a judge with a data callback says it has none")
	}
}
