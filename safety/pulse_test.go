package safety_test

import (
	"testing"
	"time"

	"github.com/morris/vacuum-agents/safety"
	"github.com/morris/vacuum-agents/safety/limits"
)

// THE PULSE RIDES ON THE ZONE REGULATOR'S TARGET, NOT ON THE VALVES.
//
// Driving the valves directly would be the obvious way to chop at 5-13 Hz,
// and it would bypass the interlock and the ceiling clamp that slice 3
// exists to enforce. Moving the TARGET instead means every pulse still goes
// through a regulator that will not open both valves and will not exceed the
// ceiling, whatever the waveform asks for.
func TestThePulseMovesTheTargetBetweenTheBand(t *testing.T) {
	f := &fakeZone{pressure: 30}
	z := safety.NewZoneRegulator(f, "insert")
	p := safety.NewPulseGenerator(z, 30, 40, 8)

	seen := map[float64]bool{}
	now := time.Unix(0, 0)
	for i := 0; i < 40; i++ {
		p.TickAt(now)
		seen[z.Target()] = true
		now = now.Add(20 * time.Millisecond)
	}

	if !seen[30] {
		t.Error("the low end of the band was never commanded")
	}
	if !seen[40] {
		t.Error("the high end of the band was never commanded")
	}
	for got := range seen {
		if got < 30 || got > 40 {
			t.Errorf("target %.1f left the 30-40 band", got)
		}
	}
}

// THE BAND IS CLAMPED TO THE CEILING, like every other target on this
// machine.
func TestAPulseBandCannotExceedTheCeiling(t *testing.T) {
	f := &fakeZone{}
	z := safety.NewZoneRegulator(f, "insert")
	p := safety.NewPulseGenerator(z, 60, 95, 8)

	if got := p.High(); got > limits.MaxPressureStimulationMmHg {
		t.Errorf("pulse high = %.1f, above the %.1f ceiling", got, limits.MaxPressureStimulationMmHg)
	}
	if p.Low() > p.High() {
		t.Errorf("low %.1f above high %.1f", p.Low(), p.High())
	}
}

// FREQUENCY IS CLAMPED TO 5-13 Hz.
//
// The range comes from the cup documentation. Below it the chamber has time
// to equalise and it stops being a pulse; above it the solenoid cannot keep
// up and the waveform becomes whatever the valve's response time allows —
// about 100ms for small solenoids, which is already marginal at 13 Hz.
func TestPulseFrequencyIsClampedToWhatTheValvesCanDo(t *testing.T) {
	f := &fakeZone{}
	z := safety.NewZoneRegulator(f, "insert")

	for _, tc := range []struct{ asked, wantMin, wantMax float64 }{
		{0.5, 5, 13},
		{200, 5, 13},
		{8, 8, 8},
	} {
		p := safety.NewPulseGenerator(z, 30, 40, tc.asked)
		if got := p.Hz(); got < tc.wantMin || got > tc.wantMax {
			t.Errorf("asked %.1f Hz, got %.1f, want within %.0f-%.0f",
				tc.asked, got, tc.wantMin, tc.wantMax)
		}
	}
}

// STOPPING A PULSE LEAVES THE ZONE VENTED, NOT HELD HIGH.
//
// A pulse that ends on its high phase would otherwise leave the chamber
// sitting at the top of the band with nothing driving it anywhere. Stopping
// is a request to stop, and the resting state of this machine is vented.
func TestStoppingAPulseVentsRatherThanHolding(t *testing.T) {
	f := &fakeZone{pressure: 40}
	z := safety.NewZoneRegulator(f, "insert")
	p := safety.NewPulseGenerator(z, 30, 40, 8)

	now := time.Unix(0, 0)
	p.TickAt(now)

	p.Stop()

	if got := z.Target(); got != 0 {
		t.Errorf("zone target = %.1f after the pulse stopped, want 0 (vent)", got)
	}
}

// A STOPPED PULSE STAYS STOPPED. A stray tick from a loop that has not
// noticed yet must not restart stimulation.
func TestAStoppedPulseDoesNotRestartOnTheNextTick(t *testing.T) {
	f := &fakeZone{pressure: 40}
	z := safety.NewZoneRegulator(f, "insert")
	p := safety.NewPulseGenerator(z, 30, 40, 8)

	now := time.Unix(0, 0)
	p.TickAt(now)
	p.Stop()

	for i := 0; i < 10; i++ {
		now = now.Add(50 * time.Millisecond)
		p.TickAt(now)
		if got := z.Target(); got != 0 {
			t.Fatalf("a tick after Stop set the target to %.1f", got)
		}
	}
}
