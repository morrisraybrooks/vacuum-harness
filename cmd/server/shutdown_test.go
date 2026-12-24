package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// fakeServer stands in for *Server, recording what actually ran.
type fakeServer struct {
	initErr, startErr error
	inits, starts     int32
	stops             int32
}

func (f *fakeServer) Init() error  { atomic.AddInt32(&f.inits, 1); return f.initErr }
func (f *fakeServer) Start() error { atomic.AddInt32(&f.starts, 1); return f.startErr }
func (f *fakeServer) Stop() error  { atomic.AddInt32(&f.stops, 1); return nil }

// A failed Start used to reach log.Fatalf, and os.Exit skips defers, so the
// agents Init had already brought up were never stopped.
func TestRunServerStopsWhenStartFails(t *testing.T) {
	s := &fakeServer{startErr: errors.New("port in use")}

	err := runServer(context.Background(), s)

	if err == nil {
		t.Fatal("runServer = nil, want the start error")
	}
	if got := atomic.LoadInt32(&s.stops); got != 1 {
		t.Errorf("Stop ran %d times after a failed Start, want 1", got)
	}
}

// A failed Init claimed nothing, so there is nothing to stop. Calling Stop
// on a server that never initialized would be the opposite bug.
func TestRunServerDoesNotStopWhenInitFails(t *testing.T) {
	s := &fakeServer{initErr: errors.New("bad config")}

	if err := runServer(context.Background(), s); err == nil {
		t.Fatal("runServer = nil, want the init error")
	}
	if got := atomic.LoadInt32(&s.starts); got != 0 {
		t.Errorf("Start ran %d times after a failed Init, want 0", got)
	}
	if got := atomic.LoadInt32(&s.stops); got != 0 {
		t.Errorf("Stop ran %d times after a failed Init, want 0", got)
	}
}

func TestRunServerStopsOnceOnContextCancel(t *testing.T) {
	s := &fakeServer{}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()

	if err := runServer(ctx, s); err != nil {
		t.Fatalf("runServer = %v, want nil on a requested shutdown", err)
	}
	if got := atomic.LoadInt32(&s.stops); got != 1 {
		t.Errorf("Stop ran %d times, want exactly 1", got)
	}
}
