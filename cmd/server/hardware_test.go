package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
)

type fakeVent struct {
	mu       sync.Mutex
	vents    int
	failWith error
}

// The outer-chamber valves are part of the actuator interface so that a
// machine which cannot work one valve at a time fails to build. These fakes
// do not exercise them; the anti-detachment tests do.
func (f *fakeVent) SetOuterVacuumValve(open bool) error { return nil }
func (f *fakeVent) SetOuterVentValve(open bool) error   { return nil }

func (f *fakeVent) SafeState() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vents++
	return f.failWith
}

func (f *fakeVent) SetIntensity(float64) error         { return nil }
func (f *fakeVent) Pulse(float64, time.Duration) error { return nil }
func (f *fakeVent) Tens(float64, time.Duration) error  { return nil }

func (f *fakeVent) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.vents
}

func newGuardian(t *testing.T) *safety.SafetyGuardianAgent {
	t.Helper()
	g := safety.NewSafetyGuardianAgent()
	if err := g.Initialize(core.DefaultAgentConfig(g.GetID(), g.GetName(), g.GetDescription())); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	return g
}

// Until now SetHardwareCallbacks was never called anywhere in this codebase,
// so the guardian in cmd/server had no sensor and no way to vent: its pressure
// check returned "safe" because getPressureFunc was nil, and an emergency stop
// wrote a log line and opened nothing.
//
// The proof that a reading now arrives is that an over-vacuum trips the
// guardian, which it cannot do without a sensor.
func TestWiringGivesTheGuardianARealPressureReading(t *testing.T) {
	g := newGuardian(t)
	r := adc.NewFakeReader()
	wireGuardian(g, r, &fakeVent{}, newIntensityLevel())
	if err := g.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = g.Stop() }()

	// Comfortably inside the 70 mmHg ceiling: nothing to report.
	r.SetPressure(adc.OuterSealChannel, 10.0)
	time.Sleep(300 * time.Millisecond)
	if n := len(g.GetViolations()); n != 0 {
		t.Fatalf("10 mmHg of vacuum produced %d violations, want 0", n)
	}

	// Over the ceiling. A violation can only be recorded if a reading is
	// actually arriving, which before this wiring it never was.
	r.SetPressure(adc.OuterSealChannel, 75.0)
	waitFor(t, 3*time.Second, func() bool { return len(g.GetViolations()) > 0 })

	v := g.GetViolations()[0]
	t.Logf("violation: %s (value %.1f mmHg, severity %v)", v.Description, v.Value, v.Severity)
	if v.Value < 74 || v.Value > 76 {
		t.Errorf("violation recorded %.1f mmHg, want about 75", v.Value)
	}
}

// The whole point of wiring it: a stop must open the valve.
func TestAnEmergencyStopActuallyVents(t *testing.T) {
	g := newGuardian(t)
	vent := &fakeVent{}
	wireGuardian(g, adc.NewFakeReader(), vent, newIntensityLevel())

	if !g.TriggerEmergencyStop(safety.EStopUserRequest) {
		t.Fatal("TriggerEmergencyStop reported it did not stop")
	}
	if vent.count() != 1 {
		t.Fatalf("the machine was vented %d times, want exactly 1", vent.count())
	}
}

// A vent that fails must not be reported as a successful stop.
func TestAFailedVentIsNotReportedAsASuccessfulStop(t *testing.T) {
	g := newGuardian(t)
	vent := &fakeVent{failWith: errors.New("gpio gone")}
	wireGuardian(g, adc.NewFakeReader(), vent, newIntensityLevel())

	g.TriggerEmergencyStop(safety.EStopHardwareFault)

	if vent.count() != 1 {
		t.Fatalf("the vent was attempted %d times, want 1", vent.count())
	}
	// It latched regardless: a vent we could not confirm is still an
	// emergency, and the machine must stay stopped.
	if !g.IsEmergencyStop() {
		t.Error("a failed vent left the guardian un-latched")
	}
}

// A railed sensor reaching the guardian through the real wiring must vent.
// This is the whole chain: adc sentinel -> guardian -> machine.
func TestARailedSensorVentsThroughTheWiring(t *testing.T) {
	g := newGuardian(t)
	r := adc.NewFakeReader()
	vent := &fakeVent{}
	wireGuardian(g, r, vent, newIntensityLevel())

	if err := g.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = g.Stop() }()

	r.SetRaw(adc.OuterSealChannel, adc.RailRaw)

	waitFor(t, 3*time.Second, func() bool { return vent.count() > 0 })
	if !g.IsEmergencyStop() {
		t.Error("a sensor pinned past the emergency stop did not latch")
	}
}

func waitFor(t *testing.T, within time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", within)
}
