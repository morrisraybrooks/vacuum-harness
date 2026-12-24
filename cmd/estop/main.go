// Command estop is the vacuum controller's emergency stop.
//
// It runs alone, by design. No web server, no database, no agents, no
// dependency on any of them. Its only job is to notice a reason to stop and
// drive the machine to the spec 5.5 safe state, then hold it there until a
// person explicitly clears it.
//
// It owns every output line on the controller and the emergency button on
// GPIO 21. libgpiod line requests are exclusive, so nothing else may claim
// those lines while this is running — including the C++ VacuumController,
// which must be disabled in the same deploy that enables this.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

const gpioConsumer = "VacuumController-EmergencyStop"

// defaultSocket lives inside the directory the systemd unit creates with
// RuntimeDirectory=estop. ProtectSystem=strict makes the rest of /run
// read-only, so a socket placed directly in /run cannot be bound at all.
const defaultSocket = "/run/estop/estop.sock"

type config struct {
	chipPath string
	spiPath  string
	spiSpeed int
	socket   string
	channels []int
	simulate bool
	// ventOnce drives the safe state once and exits, for ExecStopPost=.
	ventOnce bool

	// onReady is called once everything is wired, for tests.
	onReady func(*system)
}

// system is the wired-up emergency stop.
type system struct {
	chip     gpio.Chip
	reader   adc.Reader
	act      *actuator.Actuator
	pump     gpio.PWMLine
	latch    *estop.Latch
	button   gpio.InputLine
	watcher  *estop.ButtonWatcher
	pressure []*estop.PressureMonitor
	resetSrv *estop.ResetServer
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.chipPath, "chip", "/dev/gpiochip0", "GPIO character device")
	flag.StringVar(&cfg.spiPath, "spi", adc.DefaultSPIDevice, "spidev node for the MCP3008")
	flag.IntVar(&cfg.spiSpeed, "spi-speed", adc.DefaultSPISpeedHz, "SPI clock, Hz")
	flag.StringVar(&cfg.socket, "socket", defaultSocket, "local reset socket")
	var channelList string
	flag.StringVar(&channelList, "channels", "0,1,2",
		"pressure channels to watch (outer seal, tank, clitoral cylinder)")
	flag.BoolVar(&cfg.simulate, "simulate", false, "run against fakes, with no hardware")
	flag.BoolVar(&cfg.ventOnce, "vent-once", false,
		"drive the machine to the safe state once and exit, then stop; for ExecStopPost=")
	flag.Parse()

	for _, f := range strings.Split(channelList, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			log.Fatalf("estop: bad -channels value %q: %v", f, err)
		}
		cfg.channels = append(cfg.channels, n)
	}

	// -vent-once is a one-shot: no watchers, no socket, no signal handling.
	if cfg.ventOnce {
		if err := ventNow(cfg); err != nil {
			log.Fatalf("estop: %v", err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.SetFlags(log.LstdFlags | log.LUTC)
	if _, err := run(ctx, cfg); err != nil {
		log.Fatalf("estop: %v", err)
	}
}

// build wires the system from cfg. The caller closes it.
func build(cfg config) (*system, error) {
	s := &system{}

	if len(cfg.channels) == 0 {
		cfg.channels = []int{adc.OuterSealChannel}
	}

	if cfg.simulate {
		s.chip = gpio.NewFakeChip()
		fr := adc.NewFakeReader()
		for _, ch := range cfg.channels {
			fr.SetPressure(ch, 20)
		}
		s.reader = fr
	} else {
		chip, err := gpio.OpenChip(cfg.chipPath, gpioConsumer)
		if err != nil {
			return nil, err
		}
		s.chip = chip
		r, err := adc.OpenSPI(cfg.spiPath, cfg.spiSpeed)
		if err != nil {
			chip.Close()
			return nil, err
		}
		s.reader = r
	}

	// The pump amplitude pin is a PWM channel, not a GPIO line, so it is not
	// covered by this command's exclusive line claims. Claim it too, so
	// "owns every output line on the controller" stays true and a latch trip
	// zeroes pump duty as well as dropping enable.
	//
	// If the channel is unavailable, estop STILL STARTS with no pump channel:
	// enable-low is the authoritative cut and must never depend on sysfs. A
	// missing PWM channel may not stop the emergency stop from running.
	if cfg.simulate {
		s.pump = gpio.NewFakePWM()
	} else {
		pump, err := gpio.OpenSysfsPWM(actuator.PumpPWMChip, actuator.PumpPWMChannel, gpio.DefaultPWMPeriod)
		if err != nil {
			log.Printf("estop: pump PWM channel unavailable (%v); continuing with enable-low only, which is the authoritative cut", err)
		} else {
			s.pump = pump
		}
	}

	act, err := actuator.NewWithPump(s.chip, s.pump)
	if err != nil {
		s.Close()
		return nil, err
	}
	s.act = act

	button, err := s.chip.RequestInputActiveLowPullUp(estop.PinButton)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("estop: claim button on GPIO %d: %w", estop.PinButton, err)
	}
	s.button = button

	s.latch = estop.NewLatch(act)
	s.latch.OnTrigger(func(r estop.Reason, detail string) {
		log.Printf("EMERGENCY STOP: %s: %s", r, detail)
	})

	s.watcher = estop.NewButtonWatcher(button, s.latch, estop.DefaultButtonPoll)
	s.pressure = estop.NewPressureMonitors(s.reader, cfg.channels, s.latch,
		limits.CriticalPhaseMonitoringRateHz)
	s.resetSrv = estop.NewResetServer(cfg.socket, s.latch,
		estop.ResetConditions(button, s.reader, cfg.channels))

	return s, nil
}

// Close releases every resource the system holds.
func (s *system) Close() error {
	var errs []error
	if s.button != nil {
		errs = append(errs, s.button.Close())
	}
	if s.act != nil {
		errs = append(errs, s.act.Close())
	}
	if s.pump != nil {
		errs = append(errs, s.pump.Close())
	}
	if s.reader != nil {
		errs = append(errs, s.reader.Close())
	}
	if s.chip != nil {
		errs = append(errs, s.chip.Close())
	}
	return errors.Join(errs...)
}

// run wires everything, starts the monitors, and blocks until ctx is done.
//
// On the way out it enters the safe state unconditionally. An orderly shutdown
// that left the chambers under vacuum would be the wrong failure mode: the
// process going away is exactly when nothing is watching.
func run(ctx context.Context, cfg config) (*system, error) {
	s, err := build(cfg)
	if err != nil {
		return nil, err
	}
	defer s.Close()

	log.Printf("estop: watching button on GPIO %d, pressure channels %v, trip %.1f mmHg",
		estop.PinButton, cfg.channels, limits.EmergencyStopPressureMmHg)
	log.Printf("estop: reset socket %s", cfg.socket)
	if cfg.simulate {
		log.Printf("estop: SIMULATION MODE — no hardware is being driven")
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Only the safety watchers are fatal. The reset socket is the convenience
	// half of the reset channel: if it dies, log it loudly and keep watching.
	// Wiring its failure to be as fatal as a dead button would mean a socket
	// permission change takes down the emergency stop.
	watchers := 1 + len(s.pressure)
	done := make(chan error, watchers)
	go func() { done <- s.watcher.Run(runCtx) }()
	for _, m := range s.pressure {
		go func(m *estop.PressureMonitor) { done <- m.Run(runCtx) }(m)
	}
	go func() {
		if err := s.resetSrv.Run(runCtx); err != nil {
			log.Printf("estop: RESET SOCKET UNAVAILABLE (watchers continue): %v", err)
		}
	}()

	// Keep retrying the vent while the machine has not been confirmed safe.
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
				if s.latch.VentFailed() {
					log.Printf("estop: SAFE STATE NOT CONFIRMED — retrying vent")
					if err := s.latch.RetryVent(); err != nil {
						log.Printf("estop: vent retry failed: %v", err)
					}
				}
			}
		}
	}()

	if cfg.onReady != nil {
		cfg.onReady(s)
	}

	var runErr error
	select {
	case <-ctx.Done():
	case err := <-done:
		// A monitor stopping on its own is a failure: nothing is watching now.
		if err != nil {
			runErr = fmt.Errorf("estop: monitor stopped: %w", err)
			log.Printf("%v", runErr)
		}
	}

	cancel()

	// Vent on the way out, whatever the reason.
	if err := s.latch.Trigger(estop.ReasonShutdown, "process shutting down"); err != nil {
		log.Printf("estop: safe state on shutdown reported: %v", err)
	}

	// Give the monitors a moment to notice the cancellation.
	timeout := time.After(2 * time.Second)
	for i := 0; i < watchers; i++ {
		select {
		case <-done:
		case <-timeout:
			i = 3
		}
	}

	log.Printf("estop: stopped")
	return s, runErr
}
