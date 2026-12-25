package safety_test

import (
	"testing"

	"github.com/morris/vacuum-agents/safety"
	"github.com/morris/vacuum-agents/safety/limits"
)

// fakeTank is a tank and a pump. Pressure is the VACUUM LEVEL in mmHg below
// atmosphere, so a bigger number is a deeper vacuum, matching the convention
// the cup documents now state.
type fakeTank struct {
	pressure float64
	duty     float64
	err      error
	dutyLog  []float64
}

func (f *fakeTank) ReadTankPressure() (float64, error) { return f.pressure, f.err }
func (f *fakeTank) SetPumpDuty(d float64) error {
	f.duty = d
	f.dutyLog = append(f.dutyLog, d)
	return nil
}

// THE PUMP RUNS ONLY TO CHARGE THE TANK. That is Morris's refinement and the
// whole reason this design works: everything else — pulsing, venting — is
// valve chopping, so 5-13 Hz lands on a solenoid instead of a diaphragm
// motor.
func TestThePumpRunsWhenTheTankIsShallow(t *testing.T) {
	f := &fakeTank{pressure: 20.0}
	r := safety.NewTankRegulator(f, 40.0, 50.0)

	r.Step()

	if f.duty <= 0 {
		t.Errorf("tank at 20 with a 40-50 band: pump duty = %.2f, want > 0", f.duty)
	}
}

// AND STOPS AT THE TOP OF THE BAND.
func TestThePumpStopsWhenTheTankIsCharged(t *testing.T) {
	f := &fakeTank{pressure: 52.0}
	r := safety.NewTankRegulator(f, 40.0, 50.0)

	r.Step()

	if f.duty != 0 {
		t.Errorf("tank at 52 with a 40-50 band: pump duty = %.2f, want 0", f.duty)
	}
}

// HYSTERESIS, NOT A SETPOINT.
//
// Between the marks the pump keeps doing whatever it was doing. A regulator
// that chased a single number would switch the motor on and off continuously
// around it — the "pump chatter" anti-goal in the design: a noisy machine
// with a short-lived pump.
func TestInsideTheBandThePumpIsNotSwitched(t *testing.T) {
	f := &fakeTank{pressure: 20.0}
	r := safety.NewTankRegulator(f, 40.0, 50.0)

	r.Step() // shallow: starts pumping
	f.pressure = 45.0
	r.Step() // inside the band
	if f.duty <= 0 {
		t.Error("pump switched off inside the band while still charging")
	}

	f.pressure = 51.0
	r.Step() // charged: stops
	f.pressure = 45.0
	r.Step() // back inside the band
	if f.duty != 0 {
		t.Error("pump switched on inside the band after reaching the top")
	}
}

// THE TANK MAY NEVER HOLD MORE VACUUM THAN A ZONE IS ALLOWED TO RECEIVE.
//
// This is the safety property that makes a reservoir acceptable at all. A
// charged tank is stored energy sitting behind a valve. If a zone valve
// sticks open — or a regulator is slow — the zone equalises to whatever the
// tank holds, and it does it fast, with no pump ramp to catch it.
//
// Capping the tank at the enforced stimulation ceiling means the worst case
// of a completely failed zone valve is the zone reaching a pressure it was
// already allowed to reach. The reservoir cannot manufacture an
// over-pressure.
func TestTheTankCannotStoreMoreThanAZoneMayReceive(t *testing.T) {
	f := &fakeTank{pressure: 0}
	r := safety.NewTankRegulator(f, 70.0, 95.0) // asks for far too much

	if got := r.HighMark(); got > limits.MaxPressureStimulationMmHg {
		t.Errorf("tank high mark = %.1f, above the %.1f stimulation ceiling: "+
			"a stuck zone valve would deliver an over-pressure",
			got, limits.MaxPressureStimulationMmHg)
	}
	if got := r.LowMark(); got > r.HighMark() {
		t.Errorf("low mark %.1f above high mark %.1f", got, r.HighMark())
	}
}

// A SENSOR THAT CANNOT BE READ STOPS THE PUMP.
//
// Charging a tank blind is charging it toward whatever the pump can do, with
// nothing watching. The safe answer to "I do not know the tank pressure" is
// to stop adding vacuum.
func TestAFailedTankReadStopsThePump(t *testing.T) {
	f := &fakeTank{pressure: 20.0}
	r := safety.NewTankRegulator(f, 40.0, 50.0)

	r.Step()
	if f.duty <= 0 {
		t.Fatal("setup failed: the pump should be charging")
	}

	f.err = errTest{}
	r.Step()

	if f.duty != 0 {
		t.Errorf("tank sensor failed and the pump kept running at %.2f", f.duty)
	}
}

// STANDING DOWN STOPS THE PUMP. A safe state opens every vent; a regulator
// that kept charging into an open vent would run the pump against atmosphere
// forever.
func TestStandDownStopsThePump(t *testing.T) {
	f := &fakeTank{pressure: 20.0}
	r := safety.NewTankRegulator(f, 40.0, 50.0)

	r.Step()
	r.StandDown()

	if f.duty != 0 {
		t.Errorf("pump duty = %.2f after stand down, want 0", f.duty)
	}

	f.pressure = 10.0
	r.Step()
	if f.duty != 0 {
		t.Errorf("pump restarted after stand down: duty = %.2f", f.duty)
	}
}
