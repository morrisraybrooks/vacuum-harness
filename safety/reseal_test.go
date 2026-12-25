package safety

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/safety/limits"
)

// resealMonitor returns a monitor with the reseal timings compressed so the
// three-attempt sequence runs in milliseconds instead of six seconds.
func resealMonitor(t *testing.T, startAt float64) (*AntiDetachmentMonitor, *fakeAVL, *stopLog) {
	t.Helper()
	hw := newFakeAVL(startAt)
	m := NewAntiDetachmentMonitor(hw)
	m.SetResponseDelay(0)
	m.SetResealTimings(10*time.Millisecond, 5*time.Millisecond)

	stops := &stopLog{}
	m.SetEmergencyStop(stops.add)
	t.Cleanup(func() { _ = m.Stop() })
	return m, hw, stops
}

// stopLog collects emergency stop reasons. Guarded, because they arrive from
// the reseal goroutine.
type stopLog struct {
	mu      sync.Mutex
	reasons []string
}

func (s *stopLog) add(reason string) {
	s.mu.Lock()
	s.reasons = append(s.reasons, reason)
	s.mu.Unlock()
}

func (s *stopLog) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reasons)
}

// waitFor polls until cond holds or the deadline passes.
func waitFor(within time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return cond()
}

// detach drives the monitor to DETACHED, moving the SENSOR as well as feeding
// readings: the reseal sequence re-reads the sensor to judge success, so a
// test that only fed readings would have it find a healthy seal.
func detach(m *AntiDetachmentMonitor, hw *fakeAVL, p float64) {
	hw.setPressure(p)
	m.ProcessReading(p)
	m.ProcessReading(p)
}

// The reseal ladder: 50%, then 70%, then 90%, capped at 95%.
//
// The reference increments the attempt counter BEFORE computing the power, so
// base 0.3 plus n * 0.2 gives 0.5, 0.7, 0.9 - which is what its own comment
// claims and, unusually for this codebase, what it actually does.
func TestTheResealPowerLadder(t *testing.T) {
	cases := []struct {
		attempt int
		want    float64
	}{
		{1, 0.5},
		{2, 0.7},
		{3, 0.9},
		{4, 0.95}, // capped, though attempt 4 never runs
	}
	for _, c := range cases {
		if got := resealPower(c.attempt); got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("attempt %d -> %.2f power, want %.2f", c.attempt, got, c.want)
		}
	}
	if limits.MaxResealAttempts != 3 {
		t.Errorf("MaxResealAttempts = %d, the ladder above assumes 3", limits.MaxResealAttempts)
	}
}

// A reseal attempt closes the vent and drives the pump to that attempt's power.
func TestAResealAttemptClosesTheVentAndDrivesThePump(t *testing.T) {
	m, hw, _ := resealMonitor(t, 70)

	detach(m, hw, 44) // DETACHED -> starts the reseal sequence

	// Wait for the attempt to actually reach the machine: startReseal sets
	// the state before its goroutine touches the pump.
	if !waitFor(2*time.Second, func() bool { return m.ResealAttempts() >= 1 }) {
		t.Fatalf("no reseal attempt was made; state is %v", m.State())
	}

	_, vent, pump, speed := hw.snapshot()
	if vent {
		t.Error("the vent was left open during a reseal attempt")
	}
	if !pump {
		t.Error("the pump was not enabled for the reseal attempt")
	}
	if speed < 45 || speed > 55 {
		t.Errorf("first reseal attempt ran the pump at %.0f%%, want about 50%%", speed)
	}
}

// All three attempts failing is SEAL_LOST, and SEAL_LOST ends the session
// with an emergency stop.
func TestThreeFailedResealsLoseTheSealAndStopTheMachine(t *testing.T) {
	m, hw, stops := resealMonitor(t, 70)

	// The pressure never recovers, so every attempt fails.
	detach(m, hw, 44)

	if !waitFor(3*time.Second, func() bool { return m.State() == StateSealLost }) {
		t.Fatalf("expected SEAL_LOST after three failed attempts, got %v", m.State())
	}
	if got := m.ResealAttempts(); got != limits.MaxResealAttempts {
		t.Errorf("made %d reseal attempts, want %d", got, limits.MaxResealAttempts)
	}
	// The stop is raised just after the state latches, so wait for it.
	if !waitFor(2*time.Second, func() bool { return stops.count() > 0 }) {
		t.Error("losing the seal raised no emergency stop")
	}
}

// A seal that comes back is a success: the sequence stops and the machine
// returns to ATTACHED.
func TestASuccessfulResealReturnsToAttached(t *testing.T) {
	m, hw, stops := resealMonitor(t, 70)

	detach(m, hw, 44)

	// The first attempt restores the seal.
	hw.setPressure(66)

	if !waitFor(3*time.Second, func() bool { return m.State() == StateAttached }) {
		t.Fatalf("expected ATTACHED after a successful reseal, got %v", m.State())
	}
	if m.SuccessfulReseals() != 1 {
		t.Errorf("successful reseals = %d, want 1", m.SuccessfulReseals())
	}
	if stops.count() != 0 {
		t.Error("a successful reseal raised an emergency stop")
	}
	if _, vent, _, _ := hw.snapshot(); !vent {
		t.Error("the vent was not reopened after a successful reseal")
	}
}

// RAPID LEAK. A fast drop is a mechanical failure, not physiology: physiology
// changes slowly. It counts even while the pressure is still above the
// detachment threshold.
func TestARapidDropIsALeakEvenAboveTheThreshold(t *testing.T) {
	m, _, _ := resealMonitor(t, 70)

	// Fall 30 mmHg across ten samples: well over 5 mmHg per 100ms, but 55 is
	// still above the 50 mmHg detachment threshold.
	for _, p := range []float64{70, 68, 66, 64, 62, 60, 58, 57, 56, 55} {
		m.ProcessReading(p)
	}

	if rate := m.PressureRate(); rate <= limits.RapidLeakRateThreshold {
		t.Errorf("rate of change = %.2f mmHg/100ms, expected over %.1f", rate, limits.RapidLeakRateThreshold)
	}
	if m.State() == StateAttached {
		t.Error("a rapid pressure drop left the monitor reporting ATTACHED")
	}
}

// A slow drift of the same total size is NOT a rapid leak.
func TestASlowDriftIsNotARapidLeak(t *testing.T) {
	m, _, _ := resealMonitor(t, 70)
	// Ten samples, half a mmHg each: 5 mmHg total, nowhere near 5 per 100ms.
	for i := 0; i < 10; i++ {
		m.ProcessReading(70 - 0.5*float64(i))
	}
	if rate := m.PressureRate(); rate > limits.RapidLeakRateThreshold {
		t.Errorf("a slow drift reported %.2f mmHg/100ms as rapid", rate)
	}
}

// CRITICAL LOSS. Below the absolute minimum it is a leak whatever the
// physiological state says.
func TestCriticalLossIsALeakRegardlessOfArousal(t *testing.T) {
	m, _, _ := resealMonitor(t, 70)
	m.SetArousalLevel(1.0) // maximum compensation

	m.ProcessReading(9) // below CriticalSealThresholdMmHg
	if m.State() == StateAttached {
		t.Error("9 mmHg left the monitor reporting ATTACHED at full arousal compensation")
	}
}

// ADAPTIVE THRESHOLD. Arousal swells tissue, which lowers AVL pressure
// without the seal failing, so the threshold drops to match.
func TestTheAdaptiveThresholdFollowsArousal(t *testing.T) {
	base := limits.DefaultDetachmentThresholdMmHg
	hyst := limits.DefaultHysteresisMmHg

	cases := []struct {
		arousal float64
		want    float64
	}{
		{0.0, base}, // no compensation below the minimum arousal
		{0.2, base}, // still below ADAPTIVE_THRESHOLD_MIN_AROUSAL
		{0.5, 37.5}, // 50 * (1 - 0.5*0.5)
		{1.0, 25.0}, // 50 * (1 - 0.5)
	}
	for _, c := range cases {
		got := adaptiveThreshold(base, c.arousal, hyst)
		if got < c.want-0.01 || got > c.want+0.01 {
			t.Errorf("arousal %.1f -> threshold %.2f, want %.2f", c.arousal, got, c.want)
		}
	}

	// And it may never fall below the critical seal threshold plus hysteresis.
	floor := limits.CriticalSealThresholdMmHg + hyst
	if got := adaptiveThreshold(20, 1.0, hyst); got < floor {
		t.Errorf("a low baseline produced %.2f, under the %.2f floor", got, floor)
	}
}

// Arousal defaults to zero, so with no sensors wired the threshold is simply
// the baseline. The compensation is ready and inert.
func TestWithNoArousalWiredTheThresholdIsTheBaseline(t *testing.T) {
	m, _, _ := resealMonitor(t, 70)
	if got := m.AdaptiveThreshold(); got != limits.DefaultDetachmentThresholdMmHg {
		t.Errorf("with no arousal wired the threshold is %.2f, want the %.2f baseline",
			got, limits.DefaultDetachmentThresholdMmHg)
	}
}

// A seal failure is a HARDWARE FAULT, not a user request.
//
// The guardian maps an unrecognised reason to EStopUserRequest, so an
// emergency stop caused by a seal that could not be restored was being
// recorded as "the user asked to stop". In a safety log that is worse than
// unlabelled: it names the wrong cause, and the person it names is the one
// the machine was holding.
func TestAnUnknownStopReasonIsNotRecordedAsAUserRequest(t *testing.T) {
	if got := emergencyStopReasonFrom("seal_monitor_error"); got == EStopUserRequest {
		t.Error("a seal monitor failure was classified as a user request")
	}
	if got := emergencyStopReasonFrom("seal_monitor_error"); got != EStopHardwareFault {
		t.Errorf("seal_monitor_error -> %q, want hardware_fault", got)
	}
	if got := emergencyStopReasonFrom("something nobody has defined"); got == EStopUserRequest {
		t.Errorf("an unrecognised reason %q was classified as a user request", got)
	}

	// The four it does know still map to themselves.
	for _, r := range []EmergencyStopReason{
		EStopHardwareFault, EStopUserRequest, EStopSafetyViolation, EStopSoftwareCrash,
	} {
		if got := emergencyStopReasonFrom(string(r)); got != r {
			t.Errorf("%q -> %q, want %q", r, got, r)
		}
	}
}
