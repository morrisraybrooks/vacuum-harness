package harness

import (
	"context"
	"fmt"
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
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.rung == RungStopping {
		s.last = sm
		return RungStopping
	}

	// An unreadable sensor is a reason to stop, not permission to continue.
	if sm.Fault != nil {
		s.faults++
		s.last = sm
		if s.faults >= faultsBeforeStop {
			s.rung = RungStopping
			s.reason = fmt.Sprintf("pressure sensor unreadable on %d consecutive samples: %v", s.faults, sm.Fault)
		}
		return s.rung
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
				return s.rung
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
		} else if sm.At.Sub(s.lastHold) >= holdPeriod {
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
	return next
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
	s.th = t
	return nil
}
