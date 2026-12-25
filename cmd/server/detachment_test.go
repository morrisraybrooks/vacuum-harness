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

// fakeValves records what the monitor did to the machine.
type fakeValves struct {
	mu        sync.Mutex
	vacuum    bool
	vent      bool
	intensity float64
}

func newFakeValves() *fakeValves { return &fakeValves{vent: true} }

func (f *fakeValves) SetOuterVacuumValve(open bool) error {
	f.mu.Lock()
	f.vacuum = open
	f.mu.Unlock()
	return nil
}

func (f *fakeValves) SetOuterVentValve(open bool) error {
	f.mu.Lock()
	f.vent = open
	f.mu.Unlock()
	return nil
}

func (f *fakeValves) SetIntensity(level float64) error {
	f.mu.Lock()
	f.intensity = level
	f.mu.Unlock()
	return nil
}

func (f *fakeValves) snapshot() (vacuum, vent bool, intensity float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.vacuum, f.vent, f.intensity
}

// errReader fails every read, like an unplugged sensor.
type errReader struct{ adc.Reader }

func (errReader) ReadPressure(ch int) (float64, error) {
	return 0, errors.New("spi: no such device")
}
func (errReader) Close() error { return nil }

// A failed sensor read is reported as a failure, not smoothed into a number.
// Three in a row are what latch SYSTEM_ERROR, so inventing a reading here
// would disable that path entirely.
func TestAFailedAVLReadIsReportedNotInvented(t *testing.T) {
	hw := detachmentHW{reader: errReader{}, valves: newFakeValves()}
	if _, err := hw.ReadAVLPressure(); err == nil {
		t.Error("a failed sensor read came back as a usable pressure")
	}
}

// Pump speed arrives as a percentage and the machine takes a fraction.
func TestPumpSpeedConvertsPercentToFraction(t *testing.T) {
	v := newFakeValves()
	hw := detachmentHW{reader: adc.NewFakeReader(), valves: v}

	if err := hw.SetPumpSpeed(73); err != nil {
		t.Fatalf("SetPumpSpeed: %v", err)
	}
	if _, _, got := v.snapshot(); got < 0.72 || got > 0.74 {
		t.Errorf("73%% became intensity %.3f, want about 0.73", got)
	}

	if err := hw.SetPumpEnabled(false); err != nil {
		t.Fatalf("SetPumpEnabled(false): %v", err)
	}
	if _, _, got := v.snapshot(); got != 0 {
		t.Errorf("disabling the pump left intensity at %.3f", got)
	}
}

// THE PATH THAT MATTERS.
//
// An emergency stop raised by a DIFFERENT agent, over the bus, has to reach
// the monitor and stand it down. The system monitor's unresponsive-agent stop
// arrives exactly this way.
func TestABusEmergencyStopFromAnotherAgentStandsTheMonitorDown(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	v := newFakeValves()
	m := wireDetachment(adc.NewFakeReader(), v, bus)
	m.SetResponseDelay(0)
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = m.Stop() }()

	// Drive it into a correction: vent closed, pump running. One reading is
	// DETACHMENT_RISK, which corrects without handing over to the reseal
	// sequence - the state name is not what this test is about, the closed
	// vent is.
	m.ProcessReading(44)
	if _, vent, _ := v.snapshot(); vent {
		t.Fatalf("precondition: the vent should be closed; state is %v", m.State())
	}

	// Another agent stops the machine.
	bus.RegisterAgent("system_monitor")
	msg := core.NewAgentMessage(core.MessageEmergencyStop, "system_monitor").
		WithPayload(map[string]interface{}{
			"reason":      "software_crash",
			"description": "dialogue is not answering",
		})
	if err := bus.Send(msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.IsMonitoring() {
		time.Sleep(10 * time.Millisecond)
	}

	if m.IsMonitoring() {
		t.Error("the monitor kept running through another agent's emergency stop")
	}
	_, vent, intensity := v.snapshot()
	if !vent {
		t.Error("the vent is still closed after another agent's emergency stop")
	}
	if intensity != 0 {
		t.Errorf("the pump is still at %.2f after an emergency stop", intensity)
	}

	// And a later reading must not undo it.
	m.ProcessReading(44)
	if _, vent, _ := v.snapshot(); !vent {
		t.Error("a reading after the stop re-closed the vent")
	}
}

// The monitor's OWN emergency stop reaches the bus, so the guardian and the
// rest of the system hear it.
func TestTheMonitorsOwnEmergencyStopReachesTheBus(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	var mu sync.Mutex
	var seen int
	const watcher = "stop_watcher"
	bus.RegisterAgent(watcher)
	bus.RegisterAgentHandler(watcher, func(msg *core.AgentMessage) {
		if msg.Type == core.MessageEmergencyStop && msg.Sender == "anti_detachment" {
			mu.Lock()
			seen++
			mu.Unlock()
		}
	})
	bus.Subscribe(watcher, core.MessageEmergencyStop)

	m := wireDetachment(errReader{}, newFakeValves(), bus)
	m.SetResponseDelay(0)

	// Let the real loop run: at 100Hz three failed reads latch SYSTEM_ERROR
	// in about 30ms. Driving it through the monitoring loop rather than a
	// test-only hook keeps the production type free of one.
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = m.Stop() }()

	// Wait for the MESSAGE, not for the state. The state latches first and
	// the bus delivers afterwards, so checking `seen` the moment the state
	// flips is a race against delivery — it failed about one run in three.
	// The thing under test is that the stop reaches the bus, so that is
	// what the wait is for.
	deadline := time.Now().Add(3 * time.Second)
	var delivered int
	for time.Now().Before(deadline) {
		mu.Lock()
		delivered = seen
		mu.Unlock()
		if delivered > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	if got := m.State(); got != safety.StateSystemError {
		t.Fatalf("expected SYSTEM_ERROR, got %v", got)
	}
	if delivered == 0 {
		t.Error("the monitor latched SYSTEM_ERROR without telling anyone")
	}
}
