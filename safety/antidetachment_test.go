package safety

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/safety/limits"
)

// fakeAVL stands in for the machine's outer chamber: the AVL pressure sensor,
// the vacuum valve (SOL1), the vent valve (SOL2) and the pump.
type fakeAVL struct {
	mu sync.Mutex

	pressure float64
	readErr  error

	vacuumOpen bool
	ventOpen   bool
	pumpOn     bool
	pumpSpeed  float64

	calls []string
}

func newFakeAVL(p float64) *fakeAVL {
	// A sealed machine rests with the vent open until vacuum is applied.
	return &fakeAVL{pressure: p, ventOpen: true}
}

func (f *fakeAVL) ReadAVLPressure() (float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pressure, f.readErr
}

func (f *fakeAVL) SetVacuumValve(open bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vacuumOpen = open
	f.calls = append(f.calls, "vacuum")
	return nil
}

func (f *fakeAVL) SetVentValve(open bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ventOpen = open
	f.calls = append(f.calls, "vent")
	return nil
}

func (f *fakeAVL) SetPumpEnabled(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pumpOn = on
	f.calls = append(f.calls, "pumpEnable")
	return nil
}

func (f *fakeAVL) SetPumpSpeed(percent float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pumpSpeed = percent
	f.calls = append(f.calls, "pumpSpeed")
	return nil
}

func (f *fakeAVL) snapshot() (vacuum, vent, pump bool, speed float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.vacuumOpen, f.ventOpen, f.pumpOn, f.pumpSpeed
}

func (f *fakeAVL) setPressure(p float64) {
	f.mu.Lock()
	f.pressure = p
	f.mu.Unlock()
}

// monitorOn returns a started monitor with no response delay, so a reading
// takes effect on the spot and the tests do not race a timer.
func monitorOn(t *testing.T, startAt float64) (*AntiDetachmentMonitor, *fakeAVL) {
	t.Helper()
	hw := newFakeAVL(startAt)
	m := NewAntiDetachmentMonitor(hw)
	m.SetResponseDelay(0)
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = m.Stop() })
	return m, hw
}

// The ladder, straight from the reference: 60 warns, 50 is a risk, and below
// 50 minus the hysteresis the cup counts as detached.
//
// DETACHED is reachable only THROUGH DetachmentRisk. In the reference the
// ATTACHED case can promote at most to DETACHMENT_RISK however far the
// pressure has fallen, so a cup that lets go between two samples takes two
// samples to be called detached - 20ms at the monitoring rate.
func TestTheDetachmentLadder(t *testing.T) {
	cases := []struct {
		pressure float64
		want     DetachmentState
	}{
		{70, StateAttached},
		{59, StateWarning},
		{49, StateDetachmentRisk},
		{44, StateDetachmentRisk}, // one step from ATTACHED gets no further
	}
	for _, c := range cases {
		m, _ := monitorOn(t, 70)
		m.ProcessReading(c.pressure)
		if got := m.State(); got != c.want {
			t.Errorf("%.0f mmHg -> %v, want %v", c.pressure, got, c.want)
		}
	}
}

// And the second sample completes the fall, which starts the reseal sequence.
//
// DETACHED is no longer somewhere the monitor rests: reaching it begins the
// progressive reseal, so the observable consequence is an attempt being made,
// not a state sitting still.
func TestASustainedLossStartsAReseal(t *testing.T) {
	m, hw := monitorOn(t, 70)
	hw.setPressure(44)
	m.ProcessReading(44)
	m.ProcessReading(44)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.ResealAttempts() < 1 {
		time.Sleep(time.Millisecond)
	}
	if m.ResealAttempts() < 1 {
		t.Errorf("two readings at 44 mmHg made no reseal attempt; state is %v", m.State())
	}
}

// Hysteresis: recovering takes MORE than crossing back over the line, or the
// state flaps once per sample at the boundary.
func TestRecoveryNeedsToClearTheHysteresis(t *testing.T) {
	m, _ := monitorOn(t, 70)

	m.ProcessReading(59) // WARNING
	if m.State() != StateWarning {
		t.Fatalf("expected WARNING, got %v", m.State())
	}

	m.ProcessReading(61) // over the line, inside the hysteresis
	if m.State() != StateWarning {
		t.Errorf("61 mmHg cleared WARNING, but recovery needs over %.0f", limits.WarningThresholdMmHg+limits.DefaultHysteresisMmHg)
	}

	m.ProcessReading(66) // over 60 + 5
	if m.State() != StateAttached {
		t.Errorf("66 mmHg should be ATTACHED again, got %v", m.State())
	}
}

// THE RESPONSE. Ported as written: the pump runs, the vacuum valve opens and
// the VENT VALVE CLOSES.
func TestDetachmentRunsThePumpAndClosesTheVent(t *testing.T) {
	m, hw := monitorOn(t, 70)

	// One reading is DETACHMENT_RISK, which is the plain correction and does
	// not hand over to the reseal sequence. That is the response under test.
	m.ProcessReading(44)
	if m.State() != StateDetachmentRisk {
		t.Fatalf("expected DETACHMENT_RISK, got %v", m.State())
	}

	vacuum, vent, pump, speed := hw.snapshot()
	if !vacuum {
		t.Error("the vacuum valve was not opened")
	}
	if vent {
		t.Error("the vent valve was left open")
	}
	if !pump {
		t.Error("the pump was not enabled")
	}
	if speed <= 0 {
		t.Errorf("pump speed = %.1f%%", speed)
	}
}

// The target is current + min(deficit * 1.2, 20% of the threshold), and it may
// never exceed the stimulation ceiling.
func TestTheTargetVacuumMatchesTheReference(t *testing.T) {
	cases := []struct{ current, want float64 }{
		{45, 51}, // deficit 5 -> +6
		{30, 40}, // deficit 20 -> +24, capped to +10
	}
	for _, c := range cases {
		got := targetVacuum(c.current, limits.DefaultDetachmentThresholdMmHg, limits.MaxVacuumIncreasePercent)
		if got != c.want {
			t.Errorf("current %.1f -> target %.1f, want %.1f", c.current, got, c.want)
		}
	}

	// The ceiling clamp cannot be reached on the shipped threshold - at 50
	// mmHg the capped increase is 10, so the target tops out at 60 - but it
	// has to hold if the threshold is ever raised.
	if got := targetVacuum(90, 100, limits.MaxVacuumIncreasePercent); got != limits.MaxPressureStimulationMmHg {
		t.Errorf("a raised threshold produced %.1f mmHg, past the %.1f ceiling",
			got, limits.MaxPressureStimulationMmHg)
	}
}

// Recovering all the way to ATTACHED releases the correction and reopens the
// vent. Nothing else in the system would put it back.
func TestRecoveryReopensTheVent(t *testing.T) {
	m, hw := monitorOn(t, 70)

	// Held at DETACHMENT_RISK, so the correction is the plain one and the
	// reseal sequence never takes over the machine.
	m.ProcessReading(47)
	if m.State() != StateDetachmentRisk {
		t.Fatalf("expected DETACHMENT_RISK, got %v", m.State())
	}
	if _, vent, _, _ := hw.snapshot(); vent {
		t.Fatal("precondition: the vent should be closed while correcting")
	}

	m.ProcessReading(66)
	if m.State() != StateAttached {
		t.Fatalf("expected ATTACHED, got %v", m.State())
	}
	_, vent, pump, _ := hw.snapshot()
	if !vent {
		t.Error("the vent was never reopened after recovery")
	}
	if pump {
		t.Error("the pump was left running after recovery")
	}
}

// A sensor that keeps failing is a system error, and a system error is an
// emergency stop.
func TestRepeatedSensorFailuresRaiseAnEmergencyStop(t *testing.T) {
	hw := newFakeAVL(70)
	m := NewAntiDetachmentMonitor(hw)
	m.SetResponseDelay(0)

	var mu sync.Mutex
	var reasons []string
	m.SetEmergencyStop(func(reason string) {
		mu.Lock()
		reasons = append(reasons, reason)
		mu.Unlock()
	})

	hw.mu.Lock()
	hw.readErr = errors.New("spi read failed")
	hw.mu.Unlock()

	for i := 0; i < limits.MaxConsecutiveErrors; i++ {
		m.pollOnce()
	}

	if m.State() != StateSystemError {
		t.Errorf("after %d failed reads the state is %v, want SYSTEM_ERROR", limits.MaxConsecutiveErrors, m.State())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reasons) == 0 {
		t.Error("a system error raised no emergency stop")
	}
}

// An invalid reading is not a comfortable one. A railed sensor reports -1.
func TestARailedSensorIsNotTreatedAsAGoodSeal(t *testing.T) {
	hw := newFakeAVL(-1.0)
	m := NewAntiDetachmentMonitor(hw)
	m.SetResponseDelay(0)
	for i := 0; i < limits.MaxConsecutiveErrors; i++ {
		m.pollOnce()
	}
	if m.State() == StateAttached {
		t.Error("a railed sensor left the monitor reporting ATTACHED")
	}
}

// SYSTEM_ERROR is a latch: only a manual reset clears it.
func TestSystemErrorOnlyClearsOnReset(t *testing.T) {
	m, _ := monitorOn(t, 70)
	m.forceSystemError("test")

	m.ProcessReading(70) // a perfectly good reading
	if m.State() != StateSystemError {
		t.Errorf("a good reading cleared SYSTEM_ERROR; it is a latch, got %v", m.State())
	}
	if err := m.ResetSystemError(); err != nil {
		t.Fatalf("ResetSystemError: %v", err)
	}
	if m.State() != StateAttached {
		t.Errorf("after reset the state is %v, want ATTACHED", m.State())
	}
}

// THE ONE THAT MAKES THE REST SAFE.
//
// An emergency stop raised by ANY other component stops the monitoring loop
// and releases the correction. Without this, a 100Hz loop that closes the vent
// would be racing a one-shot emergency stop that opens it, every 10ms, and the
// loop would win.
func TestAnEmergencyStopElsewhereStopsTheMonitorAndReleasesTheVent(t *testing.T) {
	m, hw := monitorOn(t, 70)

	m.ProcessReading(44)
	m.ProcessReading(44) // detached: vent closed, pump running
	if _, vent, _, _ := hw.snapshot(); vent {
		t.Fatal("precondition: vent should be closed")
	}

	m.OnEmergencyStop("guardian: pressure limit exceeded")

	if m.IsMonitoring() {
		t.Error("the monitoring loop is still running after an emergency stop")
	}
	_, vent, pump, _ := hw.snapshot()
	if !vent {
		t.Error("the vent is still closed after an emergency stop")
	}
	if pump {
		t.Error("the pump is still running after an emergency stop")
	}

	// And it must not come back by itself.
	m.ProcessReading(44)
	m.ProcessReading(44)
	if _, vent, _, _ := hw.snapshot(); !vent {
		t.Error("a later reading re-closed the vent after an emergency stop")
	}
}
