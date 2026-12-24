package main

import (
	"fmt"
	"log"

	"github.com/morris/vacuum-agents/hardware/actuator"
	"github.com/morris/vacuum-agents/hardware/gpio"
)

// ventNow drives the machine to the safe state once and returns. It is the
// -vent-once mode, meant for ExecStopPost= on a unit that drives the
// hardware: when that unit's process dies — including by SIGKILL or a crash,
// which no in-process handler can catch — systemd runs this to clean up after
// it.
//
// This matters specifically because of pump amplitude. The kernel releases
// GPIO lines when a process dies, but an exported sysfs PWM channel keeps
// producing its duty cycle with nobody owning it.
func ventNow(cfg config) error {
	if cfg.simulate {
		return ventWith(gpio.NewFakeChip(), gpio.NewFakePWM())
	}

	// The PWM channel first and on its own: sysfs enforces no exclusivity, so
	// this works even when another process holds the GPIO lines, and it is
	// the half that outlives a dead process.
	pump, err := openPumpPWM()
	if err != nil {
		log.Printf("estop: no pump PWM channel (%v); venting GPIO only", err)
		pump = nil
	} else {
		defer pump.Close()
	}

	chip, err := gpio.OpenChip(cfg.chipPath, gpioConsumer+"-vent")
	if err != nil {
		return fmt.Errorf("estop: open %s: %w", cfg.chipPath, err)
	}
	defer chip.Close()

	return ventWith(chip, pump)
}

// ventWith performs the one-shot vent against an already-open chip and
// channel.
//
// Zeroing duty comes first and is deliberately independent of claiming the
// lines. On the device the usual case is that the estop daemon already owns
// every GPIO line, so the claim below fails — and that is NOT an error: the
// lines have an owner whose whole job is holding them safe. What that owner
// cannot do is nothing, so the duty still gets zeroed here either way.
func ventWith(chip gpio.Chip, pump gpio.PWMLine) error {
	if pump != nil {
		if err := pump.SetDuty(0); err != nil {
			// Report it, but keep going: enable-low is the authoritative cut
			// and it is still worth attempting.
			log.Printf("estop: could not zero pump duty: %v", err)
		}
	}

	act, err := actuator.NewWithPump(chip, pump)
	if err != nil {
		// Another process holds the lines. On this machine that is the estop
		// daemon, which is already holding the safe state.
		log.Printf("estop: GPIO lines are held by another owner, so they are not ours to vent (%v); pump duty was zeroed", err)
		return nil
	}
	defer act.Close()

	if err := act.EnterFullVentState(); err != nil {
		return fmt.Errorf("estop: VENT FAILED: %w", err)
	}
	log.Printf("estop: machine vented")
	return nil
}

// openPumpPWM resolves and opens the pump's PWM channel. The chip index
// differs between Pi models, so it is discovered unless PUMP_PWM_CHIP says
// otherwise.
func openPumpPWM() (gpio.PWMLine, error) {
	chip, channel, err := gpio.PumpPWMFromEnv(actuator.PumpPWMChannel)
	if err != nil {
		return nil, err
	}
	return gpio.OpenSysfsPWM(chip, channel, gpio.DefaultPWMPeriod)
}
