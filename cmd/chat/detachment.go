package main

import (
	"fmt"
	"log"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
)

// valveMachine is the part of the machine the anti-detachment monitor needs.
// *machine.ActuatorMachine satisfies it.
type valveMachine interface {
	SetOuterVacuumValve(open bool) error
	SetOuterVentValve(open bool) error
	SetIntensity(level float64) error
}

// detachmentHW adapts the machine and its pressure sensor to
// safety.DetachmentHardware.
//
// A read error is RETURNED, never smoothed into a number: three in a row
// latch the monitor into SYSTEM_ERROR and raise a stop, and that behaviour
// depends on this not inventing a reading.
type detachmentHW struct {
	reader adc.Reader
	valves valveMachine
}

func (h detachmentHW) ReadAVLPressure() (float64, error) {
	if h.reader == nil {
		return 0, fmt.Errorf("anti-detachment: no pressure sensor")
	}
	return h.reader.ReadPressure(adc.OuterSealChannel)
}

func (h detachmentHW) SetVacuumValve(open bool) error { return h.valves.SetOuterVacuumValve(open) }
func (h detachmentHW) SetVentValve(open bool) error   { return h.valves.SetOuterVentValve(open) }

// SetPumpEnabled off drives the duty to zero, which is the authoritative cut.
func (h detachmentHW) SetPumpEnabled(on bool) error {
	if on {
		return nil
	}
	return h.valves.SetIntensity(0)
}

func (h detachmentHW) SetPumpSpeed(percent float64) error {
	return h.valves.SetIntensity(percent / 100.0)
}

// chatDetachmentStop builds what the monitor calls when the seal lets go.
//
// THE TWO HALVES MUST BE JOINED HERE. cmd/server carries a stop between the
// monitor and the guardian over the message bus; the chat path has no bus,
// so without this the monitor would vent the machine and the Operator's very
// next action would drive it straight back up. Raising the guardian's
// emergency stop is what makes the refusal last: VetAction checks the stop
// before any other rule, so every later action is refused.
//
// The vent runs FIRST and unconditionally. A guardian that is already
// stopped, or that declines the call, must never cost the vent: hardware
// before bookkeeping.
func chatDetachmentStop(g *safety.SafetyGuardianAgent, vent func() error) func(string) {
	return func(reason string) {
		log.Printf("anti-detachment raised an emergency stop: %s", reason)

		if vent != nil {
			if err := vent(); err != nil {
				log.Printf("anti-detachment: venting failed: %v", err)
			}
		}

		if g != nil {
			g.TriggerEmergencyStop(safety.EmergencyStopReason(
				"anti-detachment: " + reason))
		}
	}
}

// wireChatDetachment starts the anti-detachment monitor for a live chat
// session and joins it to the guardian.
func wireChatDetachment(reader adc.Reader, valves valveMachine, g *safety.SafetyGuardianAgent) (*safety.AntiDetachmentMonitor, func()) {
	m := safety.NewAntiDetachmentMonitor(detachmentHW{reader: reader, valves: valves})
	m.SetEmergencyStop(chatDetachmentStop(g, func() error { return valves.SetIntensity(0) }))

	if err := m.Start(); err != nil {
		log.Printf("anti-detachment monitor would not start (%v); the seal is NOT being watched", err)
		return m, func() {}
	}
	log.Printf("anti-detachment: watching the outer seal")
	return m, func() { _ = m.Stop() }
}
