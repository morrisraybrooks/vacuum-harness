package safety_test

import (
	"testing"

	"github.com/morris/vacuum-agents/safety"
	"github.com/morris/vacuum-agents/safety/limits"
)

// fakeZone is one chamber: its sensor and its two valves.
type fakeZone struct {
	pressure           float64
	err                error
	feedOpen, ventOpen bool
	bothOpenSeen       bool
}

func (f *fakeZone) ReadZonePressure() (float64, error) { return f.pressure, f.err }
func (f *fakeZone) SetFeedValve(open bool) error {
	f.feedOpen = open
	f.note()
	return nil
}
func (f *fakeZone) SetVentValve(open bool) error {
	f.ventOpen = open
	f.note()
	return nil
}
func (f *fakeZone) note() {
	if f.feedOpen && f.ventOpen {
		f.bothOpenSeen = true
	}
}

// FEED AND VENT MUST NEVER BE OPEN TOGETHER.
//
// Both open is the pump charging straight to atmosphere through the chamber:
// it wastes the tank, it means the zone pressure is whatever the two orifices
// settle at rather than what was asked for, and it hides a stuck valve
// because the pressure still looks plausible. The interlock is checked on
// every transition, not just at the ends.
func TestFeedAndVentAreNeverOpenTogether(t *testing.T) {
	f := &fakeZone{pressure: 0}
	z := safety.NewZoneRegulator(f, "insert")

	// BOTH DIRECTIONS, and the vent -> feed one matters most: that is the
	// order where opening before closing leaves both valves open. A test that
	// only ever climbs will pass against a regulator with no interlock at all.
	z.SetTarget(40)
	f.pressure = 0
	z.Step() // feeding
	if !f.feedOpen {
		t.Fatal("setup: expected to be feeding")
	}

	f.pressure = 60
	z.Step() // feed -> vent
	if !f.ventOpen {
		t.Fatal("setup: expected to be venting")
	}

	f.pressure = 0
	z.Step() // vent -> feed, the dangerous transition
	if !f.feedOpen {
		t.Fatal("setup: expected to be feeding again")
	}

	// And a few cycles, in case the order only breaks on a repeat.
	for i := 0; i < 10; i++ {
		f.pressure = 0
		z.Step()
		f.pressure = 60
		z.Step()
	}

	if f.bothOpenSeen {
		t.Error("feed and vent were open at the same time")
	}
}

// BELOW TARGET IT FEEDS. ABOVE TARGET IT VENTS.
func TestTheZoneChasesItsTarget(t *testing.T) {
	f := &fakeZone{pressure: 10}
	z := safety.NewZoneRegulator(f, "insert")
	z.SetTarget(40)

	z.Step()
	if !f.feedOpen {
		t.Error("zone at 10 with target 40: feed valve shut")
	}

	f.pressure = 50
	z.Step()
	if f.feedOpen {
		t.Error("zone at 50 with target 40: still feeding")
	}
	if !f.ventOpen {
		t.Error("zone at 50 with target 40: not venting")
	}
}

// A TARGET ABOVE THE CEILING IS CLAMPED, NOT OBEYED.
func TestAZoneTargetCannotExceedTheCeiling(t *testing.T) {
	f := &fakeZone{}
	z := safety.NewZoneRegulator(f, "insert")

	z.SetTarget(95)

	if got := z.Target(); got > limits.MaxPressureStimulationMmHg {
		t.Errorf("target = %.1f, above the %.1f ceiling", got, limits.MaxPressureStimulationMmHg)
	}
}

// A FAILED READ VENTS. Not "hold", not "keep feeding".
//
// A zone regulator that cannot read its own chamber has no idea what it is
// doing to the person wearing it. Holding feeds blind; holding closed leaves
// whatever pressure is already there sitting on tissue with nothing watching
// it. Venting is the only option that ends with the chamber at atmosphere.
func TestAFailedZoneReadVents(t *testing.T) {
	f := &fakeZone{pressure: 20}
	z := safety.NewZoneRegulator(f, "insert")
	z.SetTarget(40)

	z.Step()
	if !f.feedOpen {
		t.Fatal("setup failed: should be feeding")
	}

	f.err = errTest{}
	z.Step()

	if f.feedOpen {
		t.Error("sensor failed and the feed valve stayed open")
	}
	if !f.ventOpen {
		t.Error("sensor failed and the zone did not vent")
	}
}

// STANDING DOWN VENTS AND STAYS VENTED.
func TestZoneStandDownVentsAndHolds(t *testing.T) {
	f := &fakeZone{pressure: 20}
	z := safety.NewZoneRegulator(f, "insert")
	z.SetTarget(40)
	z.Step()

	z.StandDown()
	if f.feedOpen || !f.ventOpen {
		t.Errorf("after stand down: feed=%v vent=%v, want feed closed and vent open", f.feedOpen, f.ventOpen)
	}

	f.pressure = 0
	z.Step()
	if f.feedOpen {
		t.Error("zone resumed feeding after stand down")
	}
}

// A ZERO TARGET MEANS VENT, NOT "HOLD AT ZERO".
func TestATargetOfZeroVents(t *testing.T) {
	// Pressure INSIDE the deadband of zero. Above it, the ordinary
	// above-target comparison vents on its own and proves nothing about the
	// zero rule; here, only "zero means vent" opens the valve. Without it the
	// chamber holds a residual vacuum on tissue indefinitely.
	f := &fakeZone{pressure: 1.0}
	z := safety.NewZoneRegulator(f, "insert")

	z.SetTarget(0)
	z.Step()

	if f.feedOpen {
		t.Error("target 0 but the feed valve is open")
	}
	if !f.ventOpen {
		t.Error("target 0 did not open the vent")
	}
}
