package motion

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

func startedJudge(t *testing.T) *MotionJudgeAgent {
	t.Helper()
	a := NewMotionJudgeAgent()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = a.Stop() })
	return a
}

func sample(ms int64, accelZ float64) MotionData {
	return MotionData{
		TimestampMs:   ms,
		AccelerationZ: accelZ,
		Confidence:    0.9,
		IsValid:       true,
	}
}

func returnsWithin(d time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// ProcessMotionData holds a.mu and calls processSensorData, detectPatterns,
// checkViolations, onPatternDetected and onViolationDetected, each of which
// locks a.mu again. sync.RWMutex is not reentrant, so the motion judge hung
// on the first sample it was ever given, with the write lock held — which
// takes the whole agent with it.
func TestProcessMotionDataDoesNotDeadlockOnTheFirstSample(t *testing.T) {
	a := startedJudge(t)

	if !returnsWithin(2*time.Second, func() { a.ProcessMotionData(sample(1, 0.2)) }) {
		t.Fatal("ProcessMotionData did not return within 2s on the first sample: it holds a.mu and processSensorData locks a.mu again")
	}
}

// Enough samples to fill the detection window, which is what reaches
// detectPatterns, checkViolations and the two notify paths.
func TestAFullWindowOfMotionIsProcessed(t *testing.T) {
	a := startedJudge(t)

	if !returnsWithin(5*time.Second, func() {
		for i := 0; i < 200; i++ {
			// Alternate hard enough to look like real movement.
			accel := 0.2
			if i%2 == 0 {
				accel = 1.8
			}
			a.ProcessMotionData(sample(int64(i*20), accel))
		}
	}) {
		t.Fatal("processing a full window did not finish within 5s: one of detectPatterns, checkViolations, onPatternDetected or onViolationDetected re-locks a.mu")
	}

	// The agent must still answer afterwards.
	if !returnsWithin(2*time.Second, func() { _ = a.GetStats() }) {
		t.Fatal("GetStats blocked after processing motion: the agent is wedged")
	}
}

// A stopped judge must ignore data rather than hang or panic.
func TestAStoppedJudgeIgnoresMotionData(t *testing.T) {
	a := startedJudge(t)
	if err := a.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	if !returnsWithin(2*time.Second, func() { a.ProcessMotionData(sample(1, 5.0)) }) {
		t.Fatal("ProcessMotionData blocked on a stopped agent")
	}
}
