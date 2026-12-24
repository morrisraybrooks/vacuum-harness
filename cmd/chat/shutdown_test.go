package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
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

func TestSignalTriggersCleanup(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			var ran int32
			ctx, stop := signal.NotifyContext(context.Background(), sig)
			defer stop()
			done := make(chan error, 1)
			go func() {
				done <- serveWithCleanup(ctx,
					&http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()},
					func() { atomic.AddInt32(&ran, 1) })
			}()
			time.Sleep(50 * time.Millisecond)
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("serveWithCleanup = %v, want nil", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("serveWithCleanup did not return after signal")
			}
			if got := atomic.LoadInt32(&ran); got != 1 {
				t.Fatalf("cleanup ran %d times, want 1", got)
			}
		})
	}
}

// TestMainExitsCleanlyOnSignal is the test that actually drives main's own
// wiring. TestSignalTriggersCleanup above builds its own NotifyContext, so
// it passes whatever main does; only a real process can show whether main
// handles a signal or is killed by it.
//
// It re-execs this test binary as a child running main(), waits for the
// child to report it is listening, signals it, and checks how it died.
// Unhandled, SIGINT/SIGTERM kill the process and Go reports the signal in
// the exit status; handled, main returns and exits 0.
func TestMainExitsCleanlyOnSignal(t *testing.T) {
	if os.Getenv("CHAT_SIGNAL_CHILD") == "1" {
		main()
		return
	}
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			// A dummy key in a temp file, so the child never reads the real
			// settings file or needs a live API key.
			settings := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(settings,
				[]byte(`{"mistral_api_key":"test-key-not-real"}`), 0o600); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(os.Args[0], "-test.run=TestMainExitsCleanlyOnSignal")
			cmd.Env = childEnv(settings)
			stderr, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cmd.Process.Kill() }()

			// Wait for the child to be serving before signalling it.
			listening := make(chan string, 1)
			go func() {
				sc := bufio.NewScanner(stderr)
				var all []string
				for sc.Scan() {
					all = append(all, sc.Text())
					if strings.Contains(sc.Text(), "listening on") {
						listening <- strings.Join(all, "\n")
						return
					}
				}
				listening <- "EOF: " + strings.Join(all, "\n")
			}()
			select {
			case got := <-listening:
				if strings.HasPrefix(got, "EOF:") {
					t.Fatalf("child never listened: %s", got)
				}
				// If this ever says LIVE, the env guard has rotted and the test
				// is about to vent real hardware out from under whoever holds it.
				if !strings.Contains(got, "DRY-RUN") {
					t.Fatalf("child is not in dry-run; refusing to signal real hardware. log:\n%s", got)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("child never reported listening")
			}

			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}

			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			select {
			case err := <-waited:
				if err != nil {
					t.Fatalf("child exited %v after %s, want a clean exit (an unhandled signal kills the process without venting)", err, sig)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("child did not exit after %s", sig)
			}
		})
	}
}

// countingVenter records how many times each half of shutdown actually ran.
type countingVenter struct{ safes, closes int32 }

func (c *countingVenter) SafeState() error { atomic.AddInt32(&c.safes, 1); return nil }
func (c *countingVenter) Close() error     { atomic.AddInt32(&c.closes, 1); return nil }

// The hazard Review Focus 3 names is two Close() calls racing on the same
// GPIO lines. The guarantee has to live with the machine, not with one
// caller's control flow, so it must hold however many times — and from
// however many goroutines — the cleanup is invoked.
func TestVentOnceVentsExactlyOnceUnderConcurrentCalls(t *testing.T) {
	var m countingVenter
	cleanup := ventOnce(&m)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); cleanup() }()
	}
	wg.Wait()
	cleanup() // and again, long after the others finished

	if got := atomic.LoadInt32(&m.safes); got != 1 {
		t.Errorf("SafeState ran %d times, want exactly 1", got)
	}
	if got := atomic.LoadInt32(&m.closes); got != 1 {
		t.Errorf("Close ran %d times, want exactly 1 (a second Close races the GPIO lines)", got)
	}
}

// The child must never run live. On the Pi with HARDWARE_LIVE=1 exported --
// which is exactly how someone runs when they care about this fix -- an
// unscrubbed child reaches machine.Open, vents real hardware on open, and
// contends for the GPIO lines with whatever already holds them. Two
// processes cannot co-own the actuator. This is invisible on a dev laptop
// (no /dev/gpiochip0, falls back to dry-run) and bites once, on the device.
func TestChildEnvNeverInheritsLiveHardware(t *testing.T) {
	t.Setenv("HARDWARE_LIVE", "1")
	t.Setenv("GPIO_CHIP", "/dev/gpiochip0")

	env := childEnv("/tmp/settings.json")

	// exec.Cmd uses the LAST value for a duplicated key, so scan backwards.
	last := func(key string) string {
		for i := len(env) - 1; i >= 0; i-- {
			if strings.HasPrefix(env[i], key+"=") {
				return strings.TrimPrefix(env[i], key+"=")
			}
		}
		return "<unset>"
	}
	if got := last("HARDWARE_LIVE"); got != "0" {
		t.Errorf("child HARDWARE_LIVE = %q, want \"0\" -- the child would drive real hardware", got)
	}
	if got := last("GPIO_CHIP"); got == "/dev/gpiochip0" {
		t.Errorf("child GPIO_CHIP = %q, want a path that cannot open", got)
	}
}

// childEnv builds the environment for the re-exec'd child. HARDWARE_LIVE
// and GPIO_CHIP are forced off LAST, so they win over anything the parent
// shell exported: exec.Cmd uses the last value for a duplicated key.
func childEnv(settingsPath string) []string {
	return append(os.Environ(),
		"CHAT_SIGNAL_CHILD=1",
		"CHAT_ADDR=127.0.0.1:0",
		"CHAT_SETTINGS="+settingsPath,
		"MISTRAL_API_KEY=test-key-not-real",
		// Never live. See TestChildEnvNeverInheritsLiveHardware.
		"HARDWARE_LIVE=0",
		"GPIO_CHIP=/nonexistent/gpiochip-test",
	)
}

// A drain that times out is the one condition where an operator wants to
// know the stop was dirty. It must say so in words, not as a bare error
// string an operator has to decode.
func TestDrainTimeoutIsReportedAsADirtyStop(t *testing.T) {
	// Find a port, then let it go, so serve can bind it itself.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()

	old := shutdownGrace
	shutdownGrace = 50 * time.Millisecond
	defer func() { shutdownGrace = old }()

	started := make(chan struct{})
	var once sync.Once
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		time.Sleep(2 * time.Second) // still in flight when the grace expires
	})

	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, &http.Server{Addr: addr, Handler: mux}) }()

	// Retry until the server is actually listening. Firing once races the
	// bind: under load the GET lands before ListenAndServe is up, comes back
	// refused, and the handler never runs.
	go func() {
		c := &http.Client{Timeout: 5 * time.Second}
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			resp, err := c.Get("http://" + addr + "/slow")
			if err == nil {
				resp.Body.Close()
				return
			}
			select {
			case <-started:
				return
			default:
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("slow handler never ran")
	}
	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return")
	}

	if out := buf.String(); !strings.Contains(out, "drain did not finish") {
		t.Errorf("dirty stop not reported in plain words; got %q", out)
	}
}
