package integration

import (
	"sync"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/monitoring"
	"github.com/morris/vacuum-agents/safety"
)

type countingVent struct {
	mu    sync.Mutex
	vents int
}

func (v *countingVent) SafeState() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.vents++
	return nil
}

func (v *countingVent) count() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.vents
}

// The whole chain, with nothing faked but the valve and the sensor:
//
//	an agent deadlocks
//	  -> the monitor notices it stopped answering
//	  -> the monitor raises an emergency stop on the bus
//	  -> the safety guardian latches and vents the machine
//
// Every link here was broken earlier today. The monitor hung instead of
// reporting, the guardian had no vent to call, and its severity ladder
// graded the worst reading it can get as the gentlest. This is the test that
// says the chain is joined up.
func TestAWedgedAgentVentsTheMachine(t *testing.T) {
	bus := core.NewMessageBus(core.DefaultMessageBusConfig())
	defer bus.Stop()

	vent := &countingVent{}
	guardian := safety.NewSafetyGuardianAgent()
	guardian.SetHardwareCallbacks(
		func() float64 { return 10.0 }, // a calm, real reading
		func() float64 { return 10.0 },
		func() float64 { return 25.0 },
		func() float64 { return 0 },
		func() int { return 0 },
		func(r safety.EmergencyStopReason) bool { return vent.SafeState() == nil },
	)

	victim := newWedgedAgent()
	mon := monitoring.NewSystemMonitor()
	mon.SetVitalsRoot(t.TempDir())

	for _, a := range []core.Agent{guardian, victim, mon} {
		a.SetMessageBus(bus)
		if err := a.Initialize(core.DefaultAgentConfig(a.GetID(), a.GetName(), a.GetDescription())); err != nil {
			t.Fatalf("Initialize %s: %v", a.GetID(), err)
		}
		if err := a.Start(); err != nil {
			t.Fatalf("Start %s: %v", a.GetID(), err)
		}
	}
	defer func() { _ = mon.Stop() }()
	defer func() { _ = guardian.Stop() }()

	mon.Watch(victim.GetID())

	// Healthy: nothing should happen.
	for i := 0; i < monitoring.MissedPingsBeforeUnresponsive+1; i++ {
		_ = mon.Ping()
		time.Sleep(60 * time.Millisecond)
	}
	if vent.count() != 0 {
		t.Fatalf("the machine was vented %d times while everything was healthy", vent.count())
	}
	if guardian.IsEmergencyStop() {
		t.Fatal("the guardian latched while everything was healthy")
	}

	// Now deadlock it.
	victim.Wedge()
	defer victim.Unwedge()

	for i := 0; i < monitoring.MissedPingsBeforeUnresponsive+2; i++ {
		_ = mon.Ping()
		time.Sleep(100 * time.Millisecond)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && vent.count() == 0 {
		time.Sleep(50 * time.Millisecond)
	}

	if vent.count() == 0 {
		h := mon.GetHealth()
		t.Fatalf("a deadlocked agent did not vent the machine. unresponsive=%v problems=%v",
			h.Unresponsive, h.Problems)
	}
	if !guardian.IsEmergencyStop() {
		t.Error("the machine was vented but the guardian did not latch")
	}
	if got := guardian.GetEmergencyStopReason(); got != safety.EStopSoftwareCrash {
		t.Errorf("stop reason = %q, want %q", got, safety.EStopSoftwareCrash)
	}
	t.Logf("deadlocked agent -> vented %d time(s), guardian latched with reason %q",
		vent.count(), guardian.GetEmergencyStopReason())
}
