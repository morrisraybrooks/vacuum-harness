package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestServeReturnsNilOnContextCancel(t *testing.T) {
	srv := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if err := serve(ctx, srv); err != nil {
		t.Fatalf("serve on cancel = %v, want nil", err)
	}
}

func TestServeReturnsListenError(t *testing.T) {
	// Hold the port so ListenAndServe must fail.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	srv := &http.Server{Addr: ln.Addr().String(), Handler: http.NewServeMux()}
	if err := serve(context.Background(), srv); err == nil {
		t.Fatal("serve on busy port = nil, want error")
	}
}

func TestCleanupRunsWhenServeFails(t *testing.T) {
	var ran int32
	cleanup := func() { atomic.AddInt32(&ran, 1) }
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	err := serveWithCleanup(context.Background(),
		&http.Server{Addr: ln.Addr().String(), Handler: http.NewServeMux()}, cleanup)
	if err == nil {
		t.Fatal("want serve error")
	}
	if got := atomic.LoadInt32(&ran); got != 1 {
		t.Fatalf("cleanup ran %d times, want 1", got)
	}
}

func TestCleanupRunsOnceOnCancel(t *testing.T) {
	var ran int32
	cleanup := func() { atomic.AddInt32(&ran, 1) }
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if err := serveWithCleanup(ctx,
		&http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}, cleanup); err != nil {
		t.Fatalf("serveWithCleanup = %v, want nil", err)
	}
	if got := atomic.LoadInt32(&ran); got != 1 {
		t.Fatalf("cleanup ran %d times, want 1", got)
	}
}

// failingVenter stands in for an ActuatorMachine whose shutdown goes wrong.
type failingVenter struct{ safeErr, closeErr error }

func (f *failingVenter) SafeState() error { return f.safeErr }
func (f *failingVenter) Close() error     { return f.closeErr }

// A vent that fails on shutdown is the one thing an operator must see in the
// log. The old code dropped it with `_ = m.SafeState()`.
func TestVentAndReleaseLogsAFailedVent(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	ventAndRelease(&failingVenter{
		safeErr:  errors.New("pwm write refused"),
		closeErr: errors.New("gpio busy"),
	})

	out := buf.String()
	if !strings.Contains(out, "pwm write refused") {
		t.Errorf("vent error not logged; got %q", out)
	}
	if !strings.Contains(out, "gpio busy") {
		t.Errorf("close error not logged; got %q", out)
	}
}

func TestVentAndReleaseSaysNothingWhenItWorks(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	ventAndRelease(&failingVenter{})

	if out := buf.String(); out != "" {
		t.Errorf("clean shutdown logged %q, want silence", out)
	}
}
