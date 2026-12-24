package harness

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// Tuning the spec left to the builder. Vars, not consts, so tests can
// shorten them without sleeping for real seconds.
var (
	// holdPeriod is how long one back-off hold lasts.
	holdPeriod = 2 * time.Second
	// holdsBeforeStop is how many holds may pass with pressure still at or
	// above the warning threshold before backing off is judged to have
	// failed and the session stops.
	holdsBeforeStop = 3
	// faultsBeforeStop is how many consecutive unreadable samples end the
	// session. One dropped SPI transfer must not end a scene; a
	// disconnected sensor must.
	faultsBeforeStop = 3
	// climbWindow is the longest gap across which a rate of climb is
	// believed. A longer gap starts a new baseline instead of reporting a
	// rate computed over dead time.
	climbWindow = 500 * time.Millisecond
)

// Supervisor watches pressure for one session and publishes a rung.
//
// It never calls the LLM: a pressure response that needed a model round-trip
// would repeat the safeword defect this project already fixed. It never holds
// its mutex across a read, a sleep or a hardware call, so a vent can always
// read its state without waiting.
type Supervisor struct {
	reader adc.Reader
	period time.Duration

	// onBackOff cuts the pump, and onStop vents and ends the session. Both
	// are set once at wiring time and called WITHOUT the mutex held.
	//
	// Without these the supervisor only published a rung, and nothing acted
	// on it until the Operator happened to emit another action — so between
	// turns a pump could keep drawing above the stop threshold with the
	// screen already saying STOPPING. A decision that waits for a model call
	// is not protection.
	actMu     sync.Mutex
	onBackOff func() error
	onStop    func(reason string) error

	mu       sync.Mutex
	th       Thresholds
	rung     Rung
	last     Sample
	reason   string
	prev     Sample
	havePrev bool
	holds    int
	lastHold time.Time
	faults   int
}

// NewSupervisor returns a supervisor polling r at rateHz.
func NewSupervisor(r adc.Reader, t Thresholds, rateHz int) *Supervisor {
	if rateHz <= 0 {
		rateHz = 20
	}
	return &Supervisor{
		reader: r,
		period: time.Second / time.Duration(rateHz),
		th:     t,
	}
}

// SetActions wires what the supervisor does when it changes rung. Either may
// be nil, which is a supervisor that only reports — dry-run, and the tests
// that predate actuation.
func (s *Supervisor) SetActions(onBackOff func() error, onStop func(reason string) error) {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	s.onBackOff, s.onStop = onBackOff, onStop
}

// act fires the hook for a rung the supervisor has just entered. Called
// without s.mu: a hardware write must never happen under the lock a vent
// reads through.
func (s *Supervisor) act(entered Rung, reason string) {
	s.actMu.Lock()
	onBackOff, onStop := s.onBackOff, s.onStop
	s.actMu.Unlock()

	switch entered {
	case RungBackedOff:
		if onBackOff != nil {
			if err := onBackOff(); err != nil {
				log.Printf("pressure: backing off the pump failed: %v", err)
			}
		}
	case RungStopping:
		if onStop != nil {
			if err := onStop(reason); err != nil {
				log.Printf("pressure: STOP failed, the machine may still be drawing: %v", err)
			}
		}
	}
}

// Rung is the rung currently held.
func (s *Supervisor) Rung() Rung {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rung
}

// Last is the most recent sample.
func (s *Supervisor) Last() Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Reason says why the current rung is held, with the reading and the
// threshold in it. Empty while watching.
func (s *Supervisor) Reason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason
}

// Thresholds is the ladder in force.
func (s *Supervisor) Thresholds() Thresholds {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.th
}

// Observe advances the state machine by one sample and returns the new rung.
//
// Exported so the decisions are testable without a clock or a goroutine: Run
// is a loop over TakeSample and Observe.
func (s *Supervisor) Observe(sm Sample) Rung {
	before, after, reason := s.observe(sm)
	if after != before {
		// Fired outside the lock, and only on a transition: staying on a
		// rung must not re-cut or re-vent.
		s.act(after, reason)
	}
	return after
}

// observe is the locked core. It returns the rung held before and after this
// sample, and the reason for the one after.
func (s *Supervisor) observe(sm Sample) (before, after Rung, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before = s.rung

	if s.rung == RungStopping {
		s.last = sm
		return before, RungStopping, s.reason
	}

	// A railed channel is a reading off the top of the scale, not a sensor
	// to ignore. It stops the session whatever its neighbours say.
	if sm.Railed {
		s.rung = RungStopping
		s.reason = fmt.Sprintf("pressure channel %d is pinned at the rail, at or above where the sensor can measure: treat it as over the %.1f mmHg stop threshold",
			sm.RailedChannel, s.th.StopMmHg)
		s.last = sm
		return before, s.rung, s.reason
	}

	// An unreadable sensor is a reason to stop, not permission to continue.
	if sm.Fault != nil {
		s.faults++
		s.last = sm
		if s.faults >= faultsBeforeStop {
			s.rung = RungStopping
			s.reason = fmt.Sprintf("pressure sensor unreadable on %d consecutive samples: %v", s.faults, sm.Fault)
		}
		return before, s.rung, s.reason
	}
	s.faults = 0

	// A fast climb skips the gentleness entirely.
	if s.havePrev {
		gap := sm.At.Sub(s.prev.At)
		if gap > 0 && gap <= climbWindow {
			if rate := (sm.MmHg - s.prev.MmHg) / gap.Seconds(); rate > s.th.ClimbMmHgPerSec {
				s.rung = RungStopping
				s.reason = fmt.Sprintf("pressure climbing at %.1f mmHg/s, over the %.1f mmHg/s limit (%.1f mmHg on channel %d)",
					rate, s.th.ClimbMmHgPerSec, sm.MmHg, sm.Channel)
				s.last, s.prev = sm, sm
				return before, s.rung, s.reason
			}
		}
	}
	s.prev, s.havePrev = sm, true

	next := s.th.RungFor(sm.MmHg, s.rung)

	switch next {
	case RungBackedOff:
		if s.rung != RungBackedOff {
			// Entering the rung: this sample is the first hold.
			s.holds, s.lastHold = 1, sm.At
		} else if sm.MmHg >= s.th.WarnMmHg && sm.At.Sub(s.lastHold) >= holdPeriod {
			// Only a sample still at or above the warning threshold counts
			// as a hold that failed. Pressure sitting in the hysteresis band
			// is the back-off working, and ending the session there would be
			// a false stop explained by an untrue reason string.
			s.holds++
			s.lastHold = sm.At
		}
		if s.holds > holdsBeforeStop {
			next = RungStopping
			s.reason = fmt.Sprintf("pressure still %.1f mmHg after %d holds at or above %.1f mmHg: backing off did not work",
				sm.MmHg, holdsBeforeStop, s.th.WarnMmHg)
		} else {
			s.reason = fmt.Sprintf("pressure %.1f mmHg on channel %d, at or above the %.1f mmHg warning threshold: pump held at zero",
				sm.MmHg, sm.Channel, s.th.WarnMmHg)
		}
	case RungStopping:
		s.reason = fmt.Sprintf("pressure %.1f mmHg on channel %d, at or above the %.1f mmHg stop threshold",
			sm.MmHg, sm.Channel, s.th.StopMmHg)
	case RungWatching:
		s.holds, s.reason = 0, ""
	}

	s.rung, s.last = next, sm
	return before, next, s.reason
}

// Run polls until ctx is done.
//
// The mutex is taken only inside Observe, never across the read or the wait,
// so nothing that reads this supervisor's state can be made to queue behind
// a poll.
func (s *Supervisor) Run(ctx context.Context) error {
	t := time.NewTicker(s.period)
	defer t.Stop()

	channels := PressureChannels()
	for {
		s.Observe(TakeSample(s.reader, channels, time.Now()))
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Tighten replaces the ladder, but only downward.
//
// Settings are hot-swapped into the manager, so a ceiling lowered during a
// session must not be undone by a later save. Applied all or nothing: a
// refused call leaves every field as it was, so no half-applied ladder can
// exist.
func (s *Supervisor) Tighten(t Thresholds) error {
	if err := t.Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if t.WarnMmHg > s.th.WarnMmHg {
		return fmt.Errorf("pressure: warn may not rise from %.1f to %.1f mmHg mid-session", s.th.WarnMmHg, t.WarnMmHg)
	}
	if t.StopMmHg > s.th.StopMmHg {
		return fmt.Errorf("pressure: stop may not rise from %.1f to %.1f mmHg mid-session", s.th.StopMmHg, t.StopMmHg)
	}
	if t.ClimbMmHgPerSec > s.th.ClimbMmHgPerSec {
		// Raising this disables the fast-climb rung outright, which is the
		// same anti-goal as raising a threshold.
		return fmt.Errorf("pressure: climb limit may not rise from %.1f to %.1f mmHg/s mid-session", s.th.ClimbMmHgPerSec, t.ClimbMmHgPerSec)
	}
	if t.HysteresisMmHg < s.th.HysteresisMmHg {
		// A narrower band makes recovery easier, which loosens the ladder.
		return fmt.Errorf("pressure: hysteresis may not shrink from %.1f to %.1f mmHg mid-session", s.th.HysteresisMmHg, t.HysteresisMmHg)
	}
	s.th = t
	return nil
}

// OnBackOff and OnStop expose the wired hooks so a later layer can chain onto
// them — cmd/chat wires the machine first, where it has one, and the session
// manager second, where it has that.
func (s *Supervisor) OnBackOff() func() error {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	return s.onBackOff
}

func (s *Supervisor) OnStop() func(reason string) error {
	s.actMu.Lock()
	defer s.actMu.Unlock()
	if s.onStop == nil {
		return func(string) error { return nil }
	}
	return s.onStop
}
