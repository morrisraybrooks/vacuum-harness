package estop

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

// ResetConditions returns the safety gate for clearing the latch.
//
// Ported from EmergencyStop::validateResetConditions, with the checks that the
// C++ left as a comment ("check all pressures are within safe limits") actually
// implemented. It refuses while:
//
//   - the emergency stop button is still held,
//   - the button cannot be read,
//   - the pressure sensor cannot be read,
//   - the sensor is pinned at the rail or reading outside its range,
//   - the pressure is still at or above the emergency stop threshold.
//
// Every one of these is "we cannot show the machine is safe", which is not the
// same as "the machine is unsafe" — but it is the same answer: do not reset.
func ResetConditions(button gpio.InputLine, r adc.Reader, channels []int) func() error {
	return func() error {
		if button != nil {
			held, err := button.Active()
			if err != nil {
				return fmt.Errorf("estop: cannot read the emergency button: %w", err)
			}
			if held {
				return errors.New("estop: emergency button is still held")
			}
		}

		if r != nil {
			for _, channel := range channels {
				raw, err := r.ReadRaw(channel)
				if err != nil {
					return fmt.Errorf("estop: cannot read pressure channel %d: %w", channel, err)
				}
				p, err := r.ReadPressure(channel)
				if err != nil {
					return fmt.Errorf("estop: cannot read pressure channel %d: %w", channel, err)
				}
				if adc.IsPressureChannel(channel) && raw <= BottomRailRaw {
					return fmt.Errorf("estop: pressure channel %d is bottom-railed (raw %d): sensor disconnected", channel, raw)
				}
				if p < limits.MinValidPressure {
					return fmt.Errorf("estop: pressure channel %d is pinned at the rail (reading %.2f)", channel, p)
				}
				if p > limits.MaxValidPressure {
					return fmt.Errorf("estop: pressure channel %d reads %.2f mmHg, outside the sensor range", channel, p)
				}
				if p >= limits.EmergencyStopPressureMmHg {
					return fmt.Errorf("estop: pressure on channel %d is still %.2f mmHg, at or above the %.1f mmHg limit",
						channel, p, limits.EmergencyStopPressureMmHg)
				}
			}
		}
		return nil
	}
}

// ResetServer is the local control channel for the emergency stop.
//
// It is a Unix domain socket at mode 0600, deliberately not an HTTP server:
// this process must not depend on a web stack, and the reset must not be
// reachable from the network. Commands are one line each:
//
//	reset  -> "ok" or "refused: <reason>"
//	status -> "latched <reason> <detail>" or "clear"
type ResetServer struct {
	path  string
	latch *Latch
	check func() error
}

// NewResetServer returns a server that will listen on path.
func NewResetServer(path string, l *Latch, check func() error) *ResetServer {
	return &ResetServer{path: path, latch: l, check: check}
}

// Run listens until ctx is done, then removes the socket file.
func (s *ResetServer) Run(ctx context.Context) error {
	// A socket left by a previous run would make Listen fail.
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("estop: clear stale socket %s: %w", s.path, err)
	}

	ln, err := net.Listen("unix", s.path)
	if err != nil {
		return fmt.Errorf("estop: listen on %s: %w", s.path, err)
	}
	// Owner-only: resetting an emergency stop is not for every local user.
	if err := os.Chmod(s.path, 0o600); err != nil {
		ln.Close()
		return fmt.Errorf("estop: chmod %s: %w", s.path, err)
	}

	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	defer os.Remove(s.path)

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return fmt.Errorf("estop: accept: %w", err)
			}
		}
		go s.serve(conn)
	}
}

func (s *ResetServer) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return
	}

	switch strings.TrimSpace(line) {
	case "reset":
		if err := s.latch.Reset(s.check); err != nil {
			fmt.Fprintf(conn, "refused: %v\n", err)
			return
		}
		fmt.Fprintln(conn, "ok")
	case "status":
		if !s.latch.Latched() {
			fmt.Fprintln(conn, "clear")
			return
		}
		reason, detail, at := s.latch.Reason()
		fmt.Fprintf(conn, "latched %s %q since %s\n", reason, detail, at.Format(time.RFC3339))
	default:
		fmt.Fprintf(conn, "error: unknown command %q, want reset or status\n", strings.TrimSpace(line))
	}
}
