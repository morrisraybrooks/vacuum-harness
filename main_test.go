package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// fakeLifecycle stands in for *Application: it records what actually ran.
type fakeLifecycle struct {
	startErr error
	starts   int32
	stops    int32
}

func (f *fakeLifecycle) Start() error { atomic.AddInt32(&f.starts, 1); return f.startErr }
func (f *fakeLifecycle) Stop() error  { atomic.AddInt32(&f.stops, 1); return nil }

// A failed Start used to reach log.Fatalf, and os.Exit skips defers, so
// Stop never ran: the knowledge graph opened by NewApplication was never
// closed. The construction has already succeeded by this point, so whatever
// it claimed has to be released however Start turns out.
func TestRunAppStopsWhenStartFails(t *testing.T) {
	app := &fakeLifecycle{startErr: errors.New("port in use")}

	err := runApp(context.Background(), app)

	if err == nil {
		t.Fatal("runApp = nil, want the start error")
	}
	if got := atomic.LoadInt32(&app.stops); got != 1 {
		t.Errorf("Stop ran %d times after a failed Start, want 1", got)
	}
}

func TestRunAppStopsOnceOnContextCancel(t *testing.T) {
	app := &fakeLifecycle{}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()

	if err := runApp(ctx, app); err != nil {
		t.Fatalf("runApp = %v, want nil on a requested shutdown", err)
	}
	if got := atomic.LoadInt32(&app.stops); got != 1 {
		t.Errorf("Stop ran %d times, want exactly 1", got)
	}
}
