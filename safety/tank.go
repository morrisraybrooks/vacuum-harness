package safety

import (
	"sync"

	"github.com/morris/vacuum-agents/safety/limits"
)

// chargeDuty is the pump duty used while charging the tank.
//
// NOT BENCH CALIBRATED. The pump either charges or it does not — this design
// deliberately does not modulate it, so there is one number rather than a
// curve. Full duty is the fastest charge and the loudest; this is a
// compromise that needs measuring against the real tank volume and pump rate.
const chargeDuty = 0.7

// TankHardware is the reservoir: its sensor and the pump that charges it.
type TankHardware interface {
	ReadTankPressure() (float64, error)
	SetPumpDuty(fraction float64) error
}

// TankRegulator holds the vacuum reservoir between two marks by running the
// pump in bursts.
//
// WHY A TANK AT ALL. There is one pump and two zones that need different
// pressures at once. A reservoir decouples them: the pump charges the tank,
// and the valves meter it out. The pump then only changes speed to charge,
// never to stimulate, so pulsing and venting happen on solenoids instead of
// a diaphragm motor.
//
// HYSTERESIS, NOT A SETPOINT. Between the marks the pump keeps doing what it
// was doing. Chasing a single number would switch the motor continuously
// around it.
//
// THE HIGH MARK IS CLAMPED TO THE STIMULATION CEILING, and that clamp is the
// reason a reservoir is acceptable on this machine. A charged tank is stored
// energy behind a valve, and it equalises FAST — there is no pump ramp to
// catch it. Capped at the ceiling, the worst case of a completely stuck zone
// valve is a zone reaching a pressure it was already allowed to reach. The
// tank cannot manufacture an over-pressure that the rest of the safety
// ladder would then have to catch.
type TankRegulator struct {
	hw TankHardware

	mu        sync.Mutex
	low, high float64
	charging  bool
	stoodDown bool
}

// NewTankRegulator builds a regulator for a band. Both marks are clamped to
// the enforced stimulation ceiling; a caller asking for more gets the
// ceiling, not an error, because refusing would leave the tank uncontrolled.
func NewTankRegulator(hw TankHardware, low, high float64) *TankRegulator {
	ceiling := limits.MaxPressureStimulationMmHg
	if high > ceiling {
		high = ceiling
	}
	if low > high {
		low = high
	}
	return &TankRegulator{hw: hw, low: low, high: high}
}

// LowMark and HighMark report the band actually in use, after clamping.
func (r *TankRegulator) LowMark() float64  { r.mu.Lock(); defer r.mu.Unlock(); return r.low }
func (r *TankRegulator) HighMark() float64 { r.mu.Lock(); defer r.mu.Unlock(); return r.high }

// Step takes one reading and drives the pump accordingly.
//
// A failed read stops the pump. Charging a tank blind is charging it toward
// whatever the pump can do with nothing watching, so the safe answer to "I
// do not know the tank pressure" is to stop adding vacuum.
func (r *TankRegulator) Step() {
	r.mu.Lock()
	if r.stoodDown {
		r.mu.Unlock()
		return
	}
	low, high := r.low, r.high
	r.mu.Unlock()

	p, err := r.hw.ReadTankPressure()
	if err != nil {
		r.setCharging(false)
		return
	}

	switch {
	case p < low:
		r.setCharging(true)
	case p >= high:
		r.setCharging(false)
		// Between the marks: leave the pump as it is. That gap IS the
		// hysteresis.
	}
}

// StandDown stops the pump and keeps it stopped.
//
// A safe state opens every vent. A regulator that kept charging into an open
// vent would run the pump against atmosphere indefinitely. Whoever stands
// this down owns restarting it.
func (r *TankRegulator) StandDown() {
	r.mu.Lock()
	r.stoodDown = true
	r.mu.Unlock()
	r.setCharging(false)
}

// Charging reports whether the pump is currently being driven.
func (r *TankRegulator) Charging() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.charging
}

func (r *TankRegulator) setCharging(on bool) {
	duty := 0.0
	if on {
		duty = chargeDuty
	}
	if err := r.hw.SetPumpDuty(duty); err != nil {
		// A pump that will not take a duty is not a reason to spin here. The
		// vent paths do not depend on this call succeeding.
		return
	}
	r.mu.Lock()
	r.charging = on
	r.mu.Unlock()
}
