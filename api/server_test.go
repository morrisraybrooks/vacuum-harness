package api

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

// TestStopClosesTheListener pins the defect that made control endpoints
// unsafe: Start ran http.ListenAndServe in a bare goroutine with no handle,
// and Stop only set isRunning = false. The listener kept serving, so a
// "stopped" harness would still accept commands.
func TestStopClosesTheListener(t *testing.T) {
	s := NewServer(0)
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	addr := s.Addr()

	resp, err := http.Get("http://" + addr + "/api/v1/health")
	if err != nil {
		t.Fatalf("health before Stop: %v", err)
	}
	resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	if _, err := http.Get("http://" + addr + "/api/v1/health"); err == nil {
		t.Fatal("server still serving after Stop: the listener was never closed")
	}
}

// TestDefaultBindIsLoopback: the server bound ":%d", every interface. Confirmed
// at runtime as LISTEN *:8080. With control endpoints that puts the machine on
// the LAN.
func TestDefaultBindIsLoopback(t *testing.T) {
	s := NewServer(0)
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Stop(context.Background())

	host, _, err := net.SplitHostPort(s.Addr())
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", s.Addr(), err)
	}
	if host != "127.0.0.1" {
		t.Errorf("bound to %q, want 127.0.0.1 — binding every interface exposes control endpoints to the LAN", host)
	}
}

func TestIsRunningIsRaceFree(t *testing.T) {
	s := NewServer(0)
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.IsRunning() }()
	}
	wg.Wait()
	if err := s.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if s.IsRunning() {
		t.Error("IsRunning true after Stop")
	}
}

// TestSetBindHostIsHonoured: binding every interface must stay possible for a
// deliberate deployment, just never by default.
func TestSetBindHostIsHonoured(t *testing.T) {
	s := NewServer(0)
	s.SetBindHost("0.0.0.0")
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Stop(context.Background())

	host, _, err := net.SplitHostPort(s.Addr())
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", s.Addr(), err)
	}
	// net.Listen on 0.0.0.0:0 binds the dual-stack wildcard and reports "::".
	// What matters is that it is a wildcard and not the loopback default.
	if ip := net.ParseIP(host); ip == nil || !ip.IsUnspecified() {
		t.Errorf("bound to %q, want a wildcard address", host)
	}
}
