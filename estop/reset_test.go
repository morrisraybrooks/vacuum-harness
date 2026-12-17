package estop_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

func resetFixture(t *testing.T) (*gpio.FakeChip, gpio.InputLine, *adc.FakeReader) {
	t.Helper()
	c := gpio.NewFakeChip()
	in, err := c.RequestInputActiveLowPullUp(estop.PinButton)
	if err != nil {
		t.Fatalf("RequestInputActiveLowPullUp: %v", err)
	}
	r := adc.NewFakeReader()
	r.SetPressure(adc.OuterSealChannel, 5)
	return c, in, r
}

// TestResetConditionsRefuseWhileButtonHeld covers Review Focus 5.
func TestResetConditionsRefuseWhileButtonHeld(t *testing.T) {
	c, in, r := resetFixture(t)
	c.SetInputActive(estop.PinButton, true)

	check := estop.ResetConditions(in, r, []int{adc.OuterSealChannel})
	err := check()
	if err == nil {
		t.Fatal("ResetConditions passed while the button is held")
	}
	if !strings.Contains(err.Error(), "button") {
		t.Errorf("error = %q, want it to mention the button", err)
	}
}

// TestResetConditionsRefuseWhilePressureHigh covers Review Focus 5.
func TestResetConditionsRefuseWhilePressureHigh(t *testing.T) {
	_, in, r := resetFixture(t)
	r.SetCalibration(adc.Calibration{Slope: 60.0, Offset: 0})
	r.SetPressure(adc.OuterSealChannel, limits.EmergencyStopPressureMmHg+5)

	check := estop.ResetConditions(in, r, []int{adc.OuterSealChannel})
	if err := check(); err == nil {
		t.Fatal("ResetConditions passed while pressure is still above the trip")
	}
}

func TestResetConditionsRefuseOnSensorError(t *testing.T) {
	_, in, r := resetFixture(t)
	r.SetError(adc.OuterSealChannel, errors.New("spi down"))

	check := estop.ResetConditions(in, r, []int{adc.OuterSealChannel})
	if err := check(); err == nil {
		t.Fatal("ResetConditions passed while the sensor cannot be read")
	}
}

// A rail-pinned sensor must not read as a safe low pressure during reset.
func TestResetConditionsRefuseOnRailPinnedSensor(t *testing.T) {
	_, in, r := resetFixture(t)
	r.SetRaw(adc.OuterSealChannel, 1023)

	check := estop.ResetConditions(in, r, []int{adc.OuterSealChannel})
	if err := check(); err == nil {
		t.Fatal("ResetConditions passed with a rail-pinned sensor")
	}
}

func TestResetConditionsPassWhenClear(t *testing.T) {
	_, in, r := resetFixture(t)
	check := estop.ResetConditions(in, r, []int{adc.OuterSealChannel})
	if err := check(); err != nil {
		t.Fatalf("ResetConditions = %v, want nil when button released and pressure low", err)
	}
}

func startServer(t *testing.T, l *estop.Latch, check func() error) string {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "estop.sock")
	srv := estop.NewResetServer(sock, l, check)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	errc := make(chan error, 1)
	go func() { errc <- srv.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sock); err == nil {
			return sock
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("reset socket never appeared")
	return ""
}

func sendReset(t *testing.T, sock string) string {
	t.Helper()
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("reset\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return strings.TrimSpace(line)
}

func TestResetServerRepliesOkOnSuccess(t *testing.T) {
	s := &stubSafer{}
	l := estop.NewLatch(s)
	if err := l.Trigger(estop.ReasonButton, "test"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	sock := startServer(t, l, func() error { return nil })

	if got := sendReset(t, sock); got != "ok" {
		t.Errorf("reply = %q, want %q", got, "ok")
	}
	if l.Latched() {
		t.Error("latch still set after a successful reset")
	}
}

func TestResetServerRepliesRefusedWithReason(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	if err := l.Trigger(estop.ReasonButton, "test"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	sock := startServer(t, l, func() error { return errors.New("button still held") })

	got := sendReset(t, sock)
	if !strings.HasPrefix(got, "refused:") {
		t.Errorf("reply = %q, want a refused: prefix", got)
	}
	if !strings.Contains(got, "button still held") {
		t.Errorf("reply = %q, want it to carry the reason", got)
	}
	if !l.Latched() {
		t.Error("latch cleared despite a refused reset")
	}
}

func TestResetServerSocketModeIs0600(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	sock := startServer(t, l, func() error { return nil })

	fi, err := os.Stat(sock)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("socket mode = %#o, want 0600", perm)
	}
}

func TestResetServerReportsStatus(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	if err := l.Trigger(estop.ReasonOverPressure, "88 mmHg"); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	sock := startServer(t, l, func() error { return nil })

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("status\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := strings.TrimSpace(line)
	if !strings.Contains(got, "latched") || !strings.Contains(got, string(estop.ReasonOverPressure)) {
		t.Errorf("status = %q, want it to report latched and the reason", got)
	}
}

func TestResetServerRejectsUnknownCommand(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	sock := startServer(t, l, func() error { return nil })

	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	conn.Write([]byte("vent\n"))
	line, _ := bufio.NewReader(conn).ReadString('\n')
	if !strings.HasPrefix(strings.TrimSpace(line), "error:") {
		t.Errorf("reply = %q, want an error: prefix", strings.TrimSpace(line))
	}
}

func TestResetServerStopsOnContextCancel(t *testing.T) {
	l := estop.NewLatch(&stubSafer{})
	sock := filepath.Join(t.TempDir(), "estop.sock")
	srv := estop.NewResetServer(sock, l, func() error { return nil })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancel")
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Error("socket file left behind after shutdown")
	}
}
