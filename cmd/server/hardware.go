package main

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/machine"
	"github.com/morris/vacuum-agents/safety"
)

// wireGuardian connects the safety guardian to a pressure sensor and a vent.
//
// Before this existed, SetHardwareCallbacks was never called anywhere in the
// codebase. The guardian therefore ran with getPressureFunc nil, which makes
// checkPressureLimit return "no violation" without looking at anything, and
// with emergencyStopFunc nil, which makes an emergency stop a log line that
// opens no valve. It reported safe because it could not see, and stopped
// nothing because it had no hands.
//
// Readings come from the outer seal channel. A negative result is the adc
// package's rail sentinel and is passed through UNCHANGED: the guardian knows
// what it means (vacuum at or above what the sensor can represent) and grades
// it critical. Clamping it to zero here would hide the most dangerous reading
// the machine can produce.
func wireGuardian(g *safety.SafetyGuardianAgent, r adc.Reader, m actuator, lvl *intensityLevel) {
	readPressure := func() float64 {
		p, err := r.ReadPressure(adc.OuterSealChannel)
		if err != nil {
			// A sensor we cannot read is not a safe sensor. Report the rail
			// sentinel so the guardian treats it as critical rather than as
			// a comfortable zero.
			log.Printf("safety: pressure read failed (%v); reporting as a sensor fault", err)
			return -1.0
		}
		return p
	}

	g.SetHardwareCallbacks(
		readPressure,
		// This is a vacuum machine: there is one pressure, and it is the
		// vacuum. Both checks read the same channel rather than inventing a
		// second quantity that no sensor measures.
		readPressure,
		// No temperature sensor is fitted, so that stays at a value which
		// cannot trip its check; adding a fake reading that always looks
		// healthy is how the pressure check came to report safe while blind,
		// and it is not repeated here.
		func() float64 { return 0 },
		// Intensity IS tracked. This used to be a hardcoded zero, which made
		// the guardian's intensity_increase ceiling compare "0 + delta"
		// against the maximum every time: the ceiling never bit however far
		// the level had actually climbed.
		lvl.get,
		func() int { return 0 },
		func(reason safety.EmergencyStopReason) bool {
			if err := m.SafeState(); err != nil {
				log.Printf("safety: EMERGENCY STOP (%s) BUT THE VENT FAILED: %v", reason, err)
				return false
			}
			// The machine is off, so the tracked level must say so. A stale
			// reading here would tell the guardian it is still working.
			lvl.reset()
			log.Printf("safety: emergency stop (%s): machine vented", reason)
			return true
		},
	)
}

// openMachine decides dry-run vs live hardware from HARDWARE_LIVE, the same
// way cmd/chat does. Live is chosen ONLY when HARDWARE_LIVE is truthy, the
// GPIO chip opens, AND the pressure sensor gives a reading: a live session
// must never start blind, because the guardian is the only thing watching.
//
// It returns the sensor, the vent, a mode label and a cleanup.
func openMachine() (adc.Reader, actuator, string, func()) {
	dry := func() (adc.Reader, actuator, string, func()) {
		return adc.NewFakeReader(), dryRunVent{}, "DRY-RUN hardware", func() {}
	}

	if !truthyEnv(os.Getenv("HARDWARE_LIVE")) {
		return dry()
	}

	chipPath := os.Getenv("GPIO_CHIP")
	if chipPath == "" {
		chipPath = "/dev/gpiochip0"
	}
	spiDevice := os.Getenv("SPI_DEVICE")
	if spiDevice == "" {
		spiDevice = "/dev/spidev0.0"
	}

	m, reader, err := machine.OpenWithSensor(chipPath, spiDevice, adc.DefaultSPISpeedHz)
	if err != nil {
		log.Printf("HARDWARE_LIVE set but the machine did not open (%v); falling back to DRY-RUN rather than driving blind", err)
		return dry()
	}

	if _, err := reader.ReadPressure(adc.OuterSealChannel); err != nil {
		log.Printf("HARDWARE_LIVE set but the pressure sensor is unreadable (%v); falling back to DRY-RUN rather than driving blind", err)
		_ = m.Close()
		return dry()
	}

	return reader, m, "LIVE hardware", func() { _ = m.Close() }
}

// dryRunVent stands in for the machine when no hardware is attached. Every
// method says plainly that nothing happened, rather than quietly succeeding:
// a dry run that looks identical to a live one is how you end up trusting a
// test that proved nothing.
type dryRunVent struct{}

func (dryRunVent) SafeState() error {
	log.Printf("machine: DRY-RUN, nothing to vent")
	return nil
}

func (dryRunVent) SetOuterVacuumValve(open bool) error {
	log.Printf("machine: DRY-RUN, would set the outer vacuum valve open=%v", open)
	return nil
}

func (dryRunVent) SetOuterVentValve(open bool) error {
	log.Printf("machine: DRY-RUN, would set the outer VENT valve open=%v", open)
	return nil
}

func (dryRunVent) SetIntensity(level float64) error {
	log.Printf("machine: DRY-RUN, would set intensity to %.2f", level)
	return nil
}

func (dryRunVent) Pulse(intensity float64, d time.Duration) error {
	log.Printf("machine: DRY-RUN, would pulse at %.2f for %s", intensity, d)
	return nil
}

func (dryRunVent) Tens(intensity float64, d time.Duration) error {
	log.Printf("machine: DRY-RUN, would run TENS at %.2f for %s", intensity, d)
	return nil
}

func truthyEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
