package fluid

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// newTestAnalyst returns an initialized analyst with the default config.
func newTestAnalyst(t *testing.T) *FluidAnalyst {
	t.Helper()
	a := NewFluidAnalyst()
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return a
}

// withinTimeout runs fn and reports whether it finished. A deadlocked call
// would hang the whole suite otherwise.
func withinTimeout(d time.Duration, fn func()) bool {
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

// DetectFluid holds a.mu and reaches DetectOrgasm, which locks a.mu again.
// sync.RWMutex is not reentrant, so any detection big enough to look like an
// orgasm deadlocks the agent — and the default config makes that reachable
// with a weight change of about a gram.
//
// The goroutine this leaks on failure is the point: it is still holding the
// lock, which is exactly what production would do.
func TestDetectFluidDoesNotDeadlockOnAnOrgasmSizedDetection(t *testing.T) {
	a := newTestAnalyst(t)

	// 1.06 g -> 1.007 ml, over the 1.0 ml orgasm threshold.
	readings := []SensorReading{{
		SensorID:    "s1",
		WeightDelta: 1.06,
		IsValid:     true,
		Timestamp:   time.Now(),
	}}

	if !withinTimeout(2*time.Second, func() { a.DetectFluid(readings) }) {
		t.Fatal("DetectFluid did not return within 2s: it holds a.mu and DetectOrgasm locks a.mu again")
	}
}

// The same deadlock through the wet-spot path, which is reached at a lower
// volume than the orgasm path.
func TestDetectFluidDoesNotDeadlockOnAWetSpotSizedDetection(t *testing.T) {
	a := newTestAnalyst(t)

	readings := []SensorReading{{
		SensorID:    "s1",
		WeightDelta: 0.7, // -> 0.665 ml: over the 0.5 wet-spot threshold, under 1.0
		IsValid:     true,
		Timestamp:   time.Now(),
	}}

	if !withinTimeout(2*time.Second, func() { a.DetectFluid(readings) }) {
		t.Fatal("DetectFluid did not return within 2s on a wet-spot sized detection")
	}
}

func TestDetectFluidReturnsNothingBelowThreshold(t *testing.T) {
	a := newTestAnalyst(t)

	readings := []SensorReading{{SensorID: "s1", WeightDelta: 0.01, IsValid: true, Timestamp: time.Now()}}
	var got []FluidDetection
	if !withinTimeout(2*time.Second, func() { got = a.DetectFluid(readings) }) {
		t.Fatal("DetectFluid hung")
	}
	if len(got) != 0 {
		t.Errorf("got %d detections from a 0.01 g change, want 0", len(got))
	}
}

// ReadSensor reports err == nil even when the reading is unusable, so a
// caller doing `if err != nil` believes a failed read succeeded. IsValid is
// the only signal, and it is easy to miss.
func TestReadSensorSignalsFailureSomewhereACallerWillSeeIt(t *testing.T) {
	a := newTestAnalyst(t)
	a.SetSensorCallbacks(
		func(string) (float64, error) { return 0, errors.New("scale offline") },
		nil, nil, nil,
	)

	reading, err := a.ReadSensor("s1")
	if reading.IsValid {
		t.Error("IsValid = true after the weight sensor errored")
	}
	if err == nil && reading.Error == "" {
		t.Fatal("neither the error nor reading.Error reports the failure; a caller has nothing to check")
	}
}

// With no callbacks wired at all, a reading comes back IsValid with every
// field zero. Nothing distinguishes "no sensors are connected" from "the
// sensors read zero", and downstream code trusts IsValid.
func TestReadSensorWithNoSensorsWiredIsNotPresentedAsAGoodReading(t *testing.T) {
	a := newTestAnalyst(t)

	reading, _ := a.ReadSensor("s1")
	if reading.IsValid && reading.WeightGrams == 0 && reading.Capacitance == 0 &&
		reading.TemperatureC == 0 && reading.DistanceMm == 0 {
		t.Error("a reading from zero wired sensors is reported IsValid with all fields zero: " +
			"no caller can tell it apart from a real zero reading")
	}
}

// When an earlier sensor succeeds and a later one fails, the error string is
// built with "; " already prepended, so it reads as a leading separator.
func TestReadSensorErrorStringIsNotPrefixedWithASeparator(t *testing.T) {
	a := newTestAnalyst(t)
	a.SetSensorCallbacks(
		func(string) (float64, error) { return 1.0, nil },                   // weight ok
		func(string) (float64, error) { return 0, errors.New("cap fault") }, // capacitive fails
		nil, nil,
	)

	reading, _ := a.ReadSensor("s1")
	if strings.HasPrefix(reading.Error, ";") {
		t.Errorf("reading.Error = %q, want no leading separator", reading.Error)
	}
	if !strings.Contains(reading.Error, "cap fault") {
		t.Errorf("reading.Error = %q, want the capacitive failure named", reading.Error)
	}
}

func TestEstimateVolumeFromWeightUsesFluidDensity(t *testing.T) {
	a := newTestAnalyst(t)
	if got := a.estimateVolumeFromWeight(10); got < 9 || got > 10 {
		t.Errorf("estimateVolumeFromWeight(10) = %v, want about 9.5 ml", got)
	}
	if got := a.estimateVolumeFromWeight(0); got != 0 {
		t.Errorf("estimateVolumeFromWeight(0) = %v, want 0", got)
	}
}

func TestClassifyStateRisesWithVolume(t *testing.T) {
	a := newTestAnalyst(t)
	small := a.classifyState(0.1)
	large := a.classifyState(50)
	if small == large {
		t.Errorf("classifyState(0.1) and classifyState(50) are both %q", small)
	}
}

func TestHistoryIsCappedSoALongSessionDoesNotGrowWithoutBound(t *testing.T) {
	a := newTestAnalyst(t)
	a.SetSensorCallbacks(func(string) (float64, error) { return 1.0, nil }, nil, nil, nil)

	for i := 0; i < 1100; i++ {
		if _, err := a.ReadSensor("s1"); err != nil {
			t.Fatalf("ReadSensor: %v", err)
		}
	}
	a.mu.RLock()
	n := len(a.history)
	a.mu.RUnlock()
	if n > 1000 {
		t.Errorf("history = %d readings after 1100 reads, want it capped at 1000", n)
	}
}

func TestLifecycleStartStopIsClean(t *testing.T) {
	a := newTestAnalyst(t)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := a.Pause(); err != nil {
		t.Errorf("Pause: %v", err)
	}
	if err := a.Resume(); err != nil {
		t.Errorf("Resume: %v", err)
	}
	if err := a.Stop(); err != nil {
		t.Errorf("Stop: %v", err)
	}
}

func TestCapabilitiesAreDeclared(t *testing.T) {
	a := newTestAnalyst(t)
	caps := a.GetCapabilities()
	if len(caps.SupportedMessageTypes) == 0 && len(caps.ProvidedServices) == 0 {
		t.Error("GetCapabilities reports neither message types nor services")
	}
}

// The sensor-polling goroutine had no exit: Stop set isActive false and the
// loop kept ticking forever, reading that field without the lock. That was
// both a leaked goroutine per agent and the data race the race detector
// reports.
func TestStopEndsTheSensorPollingGoroutine(t *testing.T) {
	a := newTestAnalyst(t)

	// The default config enables polling at 100 ms but ships no SensorIDs, so
	// ReadAllSensors iterates nothing. Name one.
	cfg := a.config
	cfg.SensorIDs = []string{"s1"}
	a.SetFluidConfig(cfg)

	var reads int64
	a.SetSensorCallbacks(func(string) (float64, error) {
		atomic.AddInt64(&reads, 1)
		return 0, nil
	}, nil, nil, nil)

	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if atomic.LoadInt64(&reads) == 0 {
		t.Fatal("the polling goroutine never read a sensor while started")
	}

	if err := a.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	after := atomic.LoadInt64(&reads)
	time.Sleep(400 * time.Millisecond)

	if got := atomic.LoadInt64(&reads); got != after {
		t.Errorf("sensors read %d more times after Stop: the polling goroutine is still running", got-after)
	}
}

// A stopped agent is re-initialized before it can start again - that is the
// BaseAgent lifecycle, not a defect - and after that round trip it must poll
// again rather than coming back silent.
func TestReinitializingAfterStopResumesPolling(t *testing.T) {
	a := newTestAnalyst(t)
	cfg := a.config
	cfg.SensorIDs = []string{"s1"}
	a.SetFluidConfig(cfg)

	var reads int64
	a.SetSensorCallbacks(func(string) (float64, error) {
		atomic.AddInt64(&reads, 1)
		return 0, nil
	}, nil, nil, nil)

	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if err := a.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
		t.Fatalf("re-Initialize: %v", err)
	}
	cfg = a.config
	cfg.SensorIDs = []string{"s1"}
	a.SetFluidConfig(cfg)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Stop()

	before := atomic.LoadInt64(&reads)
	time.Sleep(400 * time.Millisecond)
	if atomic.LoadInt64(&reads) == before {
		t.Error("no sensor reads after a restart: the agent came back silent")
	}
}
