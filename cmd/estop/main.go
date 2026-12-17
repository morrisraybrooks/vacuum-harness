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
	"syscall"
	"time"

	"github.com/morris/vacuum-agents/estop"
	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/hardware/gpio"
	"github.com/morris/vacuum-agents/safety/limits"
)

const gpioConsumer = "VacuumController-EmergencyStop"

type config struct {
	chipPath string
	spiPath  string
	spiSpeed int
	socket   string
	channel  int
	simulate bool

	// onReady is called once everything is wired, for tests.
	onReady func(*system)
}

// system is the wired-up emergency stop.
type system struct {
	chip     gpio.Chip
	reader   adc.Reader
	act      *actuator.Actuator
	latch    *estop.Latch
	button   gpio.InputLine
	watcher  *estop.ButtonWatcher
	pressure *estop.PressureMonitor
	resetSrv *estop.ResetServer
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.chipPath, "chip", "/dev/gpiochip0", "GPIO character device")
	flag.StringVar(&cfg.spiPath, "spi", adc.DefaultSPIDevice, "spidev node for the MCP3008")
	flag.IntVar(&cfg.spiSpeed, "spi-speed", adc.DefaultSPISpeedHz, "SPI clock, Hz")
	flag.StringVar(&cfg.socket, "socket", "/run/estop.sock", "local reset socket")
	flag.IntVar(&cfg.channel, "channel", adc.OuterSealChannel, "pressure channel to watch")
	flag.BoolVar(&cfg.simulate, "simulate", false, "run against fakes, with no hardware")
	flag.Parse()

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

	if cfg.simulate {
		s.chip = gpio.NewFakeChip()
		fr := adc.NewFakeReader()
		fr.SetPressure(cfg.channel, 5)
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

	act, err := actuator.New(s.chip)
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
	s.pressure = estop.NewPressureMonitor(s.reader, cfg.channel, s.latch,
		limits.CriticalPhaseMonitoringRateHz)
	s.resetSrv = estop.NewResetServer(cfg.socket, s.latch,
		estop.ResetConditions(button, s.reader, cfg.channel))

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

	log.Printf("estop: watching button on GPIO %d, pressure channel %d, trip %.1f mmHg",
		estop.PinButton, cfg.channel, limits.EmergencyStopPressureMmHg)
	log.Printf("estop: reset socket %s", cfg.socket)
	if cfg.simulate {
		log.Printf("estop: SIMULATION MODE — no hardware is being driven")
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan error, 3)
	go func() { done <- s.watcher.Run(runCtx) }()
	go func() { done <- s.pressure.Run(runCtx) }()
	go func() { done <- s.resetSrv.Run(runCtx) }()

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
	for i := 0; i < 3; i++ {
		select {
		case <-done:
		case <-timeout:
			i = 3
		}
	}

	log.Printf("estop: stopped")
	return s, runErr
}
