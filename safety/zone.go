package safety

import (
	"log"
	"sync"

	"github.com/morris/vacuum-agents/safety/limits"
)

// zoneDeadbandMmHg is how far a zone may sit from its target before the
// regulator acts.
//
// NOT BENCH CALIBRATED. Without a deadband a bang-bang loop switches its
// valves every step, which is valve chatter in place of the pump chatter the
// tank regulator avoids. 2.0 is wide enough to ignore ADC jitter (~0.08 mmHg
// a count) and narrow enough that a 30-40 mmHg pulse band still reads as a
// pulse. Measure it.
const zoneDeadbandMmHg = 2.0

// ZoneHardware is one chamber: its pressure sensor and its two valves.
//
// Feed admits vacuum from the tank. Vent opens the chamber to atmosphere.
// Both are "open means true", matching the actuator.
type ZoneHardware interface {
	ReadZonePressure() (float64, error)
	SetFeedValve(open bool) error
	SetVentValve(open bool) error
}

// ZoneRegulator holds one chamber at a target pressure by opening its feed
// or its vent, bang-bang with a deadband.
//
// BANG-BANG ON PURPOSE. The valves are binary — there is no partial open —
// so a proportional loop would have to fake it with timing, and the first
// version of something that applies pressure to a body should be the one
// that is easiest to prove right. The design leaves the door open to
// proportional later.
//
// THE INTERLOCK IS THE POINT. Feed and vent are never open together. Both
// open is the tank charging to atmosphere through the chamber: it wastes the
// reservoir, it makes the zone pressure whatever the two orifices settle at
// rather than what was asked for, and it hides a stuck valve because the
// reading still looks plausible. Every transition closes one before opening
// the other.
//
// WHAT IS STUBBED. This loop asks "am I above or below target" and nothing
// more. It does not know how long to hold a valve open to move a given
// chamber by a given amount — that is the duty-to-mmHg curve, and it has to
// be measured: the shell is 330.2 cm³ and the insert is 16.0-30.2 cm³, so
// one set of timings cannot serve both. Until then this will overshoot and
// settle rather than approach cleanly, which is correct but not graceful.
type ZoneRegulator struct {
	hw   ZoneHardware
	name string

	mu        sync.Mutex
	target    float64
	feedOpen  bool
	ventOpen  bool
	stoodDown bool
}

// NewZoneRegulator builds a regulator for one chamber. name appears in logs
// only.
func NewZoneRegulator(hw ZoneHardware, name string) *ZoneRegulator {
	return &ZoneRegulator{hw: hw, name: name}
}

// SetTarget sets the pressure this zone should hold, in mmHg.
//
// Clamped to the enforced stimulation ceiling. A caller asking for more gets
// the ceiling rather than an error: refusing would leave the zone at
// whatever it was last doing, and a clamp is the behaviour the rest of the
// ladder already uses.
//
// A target of zero means VENT, not "hold at zero" — see Step.
func (z *ZoneRegulator) SetTarget(mmHg float64) {
	if mmHg > limits.MaxPressureStimulationMmHg {
		log.Printf("zone %s: target %.1f clamped to ceiling %.1f",
			z.name, mmHg, limits.MaxPressureStimulationMmHg)
		mmHg = limits.MaxPressureStimulationMmHg
	}
	if mmHg < 0 {
		mmHg = 0
	}
	z.mu.Lock()
	z.target = mmHg
	z.mu.Unlock()
}

// Target reports the clamped target.
func (z *ZoneRegulator) Target() float64 {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.target
}

// Step takes one reading and moves one valve.
//
// A FAILED READ VENTS. A regulator that cannot read its own chamber has no
// idea what it is doing to the person wearing it. Holding the feed open
// feeds blind; holding everything closed leaves whatever pressure is already
// there sitting on tissue with nothing watching. Venting is the only option
// that ends with the chamber at atmosphere.
func (z *ZoneRegulator) Step() {
	z.mu.Lock()
	if z.stoodDown {
		z.mu.Unlock()
		return
	}
	target := z.target
	z.mu.Unlock()

	// Zero is a request to be empty, and an empty chamber is a vented one.
	// Chasing 0 with the vent shut would hold a near-vacuum closed.
	if target <= 0 {
		z.vent()
		return
	}

	p, err := z.hw.ReadZonePressure()
	if err != nil {
		log.Printf("zone %s: sensor read failed, venting: %v", z.name, err)
		z.vent()
		return
	}

	switch {
	case p < target-zoneDeadbandMmHg:
		z.feed()
	case p > target+zoneDeadbandMmHg:
		z.vent()
	default:
		z.hold()
	}
}

// StandDown vents the zone and keeps it vented.
func (z *ZoneRegulator) StandDown() {
	z.mu.Lock()
	z.stoodDown = true
	z.mu.Unlock()
	z.vent()
}

// feed opens the feed valve, closing the vent FIRST.
func (z *ZoneRegulator) feed() {
	z.setValves(true, false)
}

// vent opens the vent valve, closing the feed FIRST.
func (z *ZoneRegulator) vent() {
	z.setValves(false, true)
}

// hold closes both. Normally-closed valves hold the chamber where it is.
func (z *ZoneRegulator) hold() {
	z.setValves(false, false)
}

// setValves moves to a valve state without ever passing through both-open.
//
// The order is what makes the interlock real: whichever valve is being
// CLOSED moves first, so the two are never open at the same instant, not
// even for the duration of one call.
func (z *ZoneRegulator) setValves(feed, vent bool) {
	if !feed && z.currentFeed() {
		z.applyFeed(false)
	}
	if !vent && z.currentVent() {
		z.applyVent(false)
	}
	if feed {
		z.applyFeed(true)
	}
	if vent {
		z.applyVent(true)
	}
}

func (z *ZoneRegulator) applyFeed(open bool) {
	if err := z.hw.SetFeedValve(open); err != nil {
		log.Printf("zone %s: feed valve: %v", z.name, err)
		return
	}
	z.mu.Lock()
	z.feedOpen = open
	z.mu.Unlock()
}

func (z *ZoneRegulator) applyVent(open bool) {
	if err := z.hw.SetVentValve(open); err != nil {
		log.Printf("zone %s: vent valve: %v", z.name, err)
		return
	}
	z.mu.Lock()
	z.ventOpen = open
	z.mu.Unlock()
}

func (z *ZoneRegulator) currentFeed() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.feedOpen
}

func (z *ZoneRegulator) currentVent() bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.ventOpen
}
