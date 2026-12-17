package motion

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// waitFor polls cond until it is true or d elapses.
func waitFor(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

// monitorGoroutines counts running monitor loops.
func monitorGoroutines() int {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	return strings.Count(string(buf[:n]), "MotionJudgeAgent).monitor")
}

// TestMonitorGoroutineStopsWithTheAgent: monitor() loops on a ticker with no
// exit path, so it outlives Stop() and keeps polling the motion sensor on a
// stopped agent, forever.
func TestMonitorGoroutineStopsWithTheAgent(t *testing.T) {
	before := monitorGoroutines()

	a := newRunningAgent(t, 10000)
	// `go a.monitor(...)` may not be scheduled the instant Start returns, so
	// wait for it rather than sampling once.
	if !waitFor(2*time.Second, func() bool { return monitorGoroutines() > before }) {
		t.Fatalf("monitor never started (before=%d, now=%d)", before, monitorGoroutines())
	}
	if err := a.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if monitorGoroutines() <= before {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("monitor goroutine outlived Stop(): still %d running, want %d",
		monitorGoroutines(), before)
}

// calibrationGoroutines counts goroutines parked in the calibration timer.
func calibrationGoroutines() int {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	return strings.Count(string(buf[:n]), "startCalibrationLocked.func1")
}

func newRunningAgent(t *testing.T, calibMs int) *MotionJudgeAgent {
	t.Helper()
	a := NewMotionJudgeAgent()
	cfg := core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())
	if err := a.Initialize(cfg); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	a.mu.Lock()
	a.config.CalibrationDurationMs = calibMs
	a.mu.Unlock()
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return a
}

// TestCalibrationGoroutineStopsWithTheAgent: the calibration timer goroutine
// is spawned with no way to cancel it. When the agent stops mid-calibration
// the goroutine survives, then wakes up and runs StopCalibration on a stopped
// agent — mutating its state and emitting a bus message from an agent that is
// no longer registered.
func TestCalibrationGoroutineStopsWithTheAgent(t *testing.T) {
	before := calibrationGoroutines()

	// Long enough that the agent is definitely stopped before it fires.
	a := newRunningAgent(t, 10000)
	if err := a.StartCalibration(); err != nil {
		t.Fatalf("StartCalibration: %v", err)
	}
	if !waitFor(2*time.Second, func() bool { return calibrationGoroutines() > before }) {
		t.Fatalf("calibration goroutine never started (before=%d, now=%d)", before, calibrationGoroutines())
	}

	if err := a.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calibrationGoroutines() <= before {
			return // goroutine exited with the agent
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("calibration goroutine outlived Stop(): still %d parked, want %d. "+
		"It will wake up later and mutate a stopped agent.",
		calibrationGoroutines(), before)
}

// TestRestartingCalibrationDoesNotStackGoroutines: each StartCalibration after
// a completed one must not leave the previous timer parked.
func TestRestartingCalibrationDoesNotStackGoroutines(t *testing.T) {
	before := calibrationGoroutines()
	a := newRunningAgent(t, 10000)
	defer a.Stop()

	for i := 0; i < 3; i++ {
		if err := a.StartCalibration(); err != nil {
			// "already calibrating" is the expected guard on repeats.
			continue
		}
		_ = a.StopCalibration()
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calibrationGoroutines() <= before {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("calibration goroutines stacked up: %d parked, want %d",
		calibrationGoroutines(), before)
}
