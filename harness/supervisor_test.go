package harness

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
)

func offsetAt(base time.Time, ms int) time.Time {
	return base.Add(time.Duration(ms) * time.Millisecond)
}

func good(base time.Time, ms int, mmHg float64) Sample {
	return Sample{MmHg: mmHg, Channel: 1, At: offsetAt(base, ms)}
}

func faulted(base time.Time, ms int) Sample {
	return Sample{Fault: errors.New("all channels unreadable"), Channel: -1, At: offsetAt(base, ms)}
}

func TestObserveBacksOffThenRecovers(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	if got := s.Observe(good(base, 0, 60)); got != RungBackedOff {
		t.Fatalf("at 60 = %v, want backed_off", got)
	}
	if got := s.Observe(good(base, 1000, 54)); got != RungWatching {
		t.Fatalf("at 54 = %v, want watching", got)
	}
}

func TestObserveStopsWhenBackingOffDoesNotWork(t *testing.T) {
	holdPeriod, holdsBeforeStop = 10*time.Millisecond, 3
	defer func() { holdPeriod, holdsBeforeStop = 2*time.Second, 3 }()

	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	var last Rung
	for i := 0; i <= holdsBeforeStop; i++ {
		last = s.Observe(good(base, i*20, 62))
	}
	if last != RungStopping {
		t.Fatalf("after %d holds at 62 = %v, want stopping", holdsBeforeStop, last)
	}
}

// Review Focus: a fast climb must not spend a hold period being gentle.
func TestObserveStopsOnAFastClimbStraightFromWatching(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	if got := s.Observe(good(base, 0, 20)); got != RungWatching {
		t.Fatalf("first sample at 20 = %v, want watching", got)
	}
	// 20 -> 30 mmHg in 500ms is 20 mmHg/s, over the 10 mmHg/s limit.
	if got := s.Observe(good(base, 500, 30)); got != RungStopping {
		t.Fatalf("after a 20 mmHg/s climb = %v, want stopping", got)
	}
}

func TestObserveIgnoresAClimbMeasuredAcrossALongGap(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	s.Observe(good(base, 0, 20))
	// Same 10 mmHg rise, but five seconds later: 2 mmHg/s, and the gap is
	// longer than the window, so it starts a new baseline either way.
	if got := s.Observe(good(base, 5000, 30)); got != RungWatching {
		t.Fatalf("after a slow rise = %v, want watching", got)
	}
}

func TestObserveToleratesATransientFault(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	for i := 0; i < faultsBeforeStop-1; i++ {
		if got := s.Observe(faulted(base, i*50)); got == RungStopping {
			t.Fatalf("fault %d of %d already stopping", i+1, faultsBeforeStop)
		}
	}
	if got := s.Observe(good(base, 500, 20)); got != RungWatching {
		t.Fatalf("after a good read = %v, want watching", got)
	}
	// The counter must have reset, or the next lone fault would stop it.
	if got := s.Observe(faulted(base, 600)); got == RungStopping {
		t.Fatal("a single fault after recovery stopped the session: the counter did not reset")
	}
}

func TestObserveStopsOnASustainedFault(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	base := time.Now()

	var last Rung
	for i := 0; i < faultsBeforeStop; i++ {
		last = s.Observe(faulted(base, i*50))
	}
	if last != RungStopping {
		t.Fatalf("after %d consecutive faults = %v, want stopping", faultsBeforeStop, last)
	}
}

func TestReasonNamesTheReadingAndTheThreshold(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	if got := s.Reason(); got != "" {
		t.Errorf("Reason() = %q on watching, want empty", got)
	}
	s.Observe(good(time.Now(), 0, 65))
	r := s.Reason()
	if !strings.Contains(r, "65") || !strings.Contains(r, "60") {
		t.Errorf("Reason() = %q, want the reading (65) and the threshold (60)", r)
	}
}

func TestRungAndLastArePublished(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 20)
	s.Observe(good(time.Now(), 0, 62))
	if got := s.Rung(); got != RungBackedOff {
		t.Errorf("Rung() = %v, want backed_off", got)
	}
	if got := s.Last().MmHg; got != 62 {
		t.Errorf("Last().MmHg = %v, want 62", got)
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 200)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return within 1s of cancel")
	}
}

func TestRunReachesStoppingFromRealReadings(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(0, 75) // above the 70 stop
	s := NewSupervisor(r, DefaultThresholds(), 200)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() { _ = s.Run(ctx) }()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if s.Rung() == RungStopping {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("Rung never reached stopping with the sensor at 75 mmHg; got %v", s.Rung())
}

// Review Focus 3: the Pulse defect on the previous branch was a lock held
// across a sleep. A vent must never wait on the supervisor.
func TestRunNeverBlocksAVent(t *testing.T) {
	s := NewSupervisor(adc.NewFakeReader(), DefaultThresholds(), 200)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.Run(ctx) }()

	var vents int64
	start := time.Now()
	for i := 0; i < 1000; i++ {
		// What a vent does to the supervisor: read its state. If Run holds a
		// lock across its poll or its sleep, these serialise behind it.
		_ = s.Rung()
		_ = s.Last()
		atomic.AddInt64(&vents, 1)
	}
	if el := time.Since(start); el > time.Second {
		t.Fatalf("1000 state reads took %v while the supervisor polled; a vent would have waited", el)
	}
	if got := atomic.LoadInt64(&vents); got != 1000 {
		t.Fatalf("vents = %d, want 1000", got)
	}
}

var errTest = errors.New("spi transfer")
