package main

import (
	"fmt"
	"log"

	"github.com/morris/vacuum-agents/core"
	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
)

// valveMachine is the part of the machine the anti-detachment monitor needs:
// the two outer-chamber valves and the pump. ActuatorMachine satisfies it;
// dryRunVent does too, so a dry run exercises the same code path.
type valveMachine interface {
	SetOuterVacuumValve(open bool) error
	SetOuterVentValve(open bool) error
	SetIntensity(level float64) error
}

// detachmentHW adapts the machine and its pressure sensor to
// safety.DetachmentHardware.
type detachmentHW struct {
	reader adc.Reader
	valves valveMachine
}

// ReadAVLPressure reads the outer seal channel.
//
// A read error is RETURNED, never smoothed into a number. Three in a row latch
// the monitor into SYSTEM_ERROR and raise an emergency stop, which is the
// behaviour that depends on this not inventing a reading.
func (h detachmentHW) ReadAVLPressure() (float64, error) {
	if h.reader == nil {
		return 0, fmt.Errorf("anti-detachment: no pressure sensor")
	}
	return h.reader.ReadPressure(adc.OuterSealChannel)
}

func (h detachmentHW) SetVacuumValve(open bool) error { return h.valves.SetOuterVacuumValve(open) }
func (h detachmentHW) SetVentValve(open bool) error   { return h.valves.SetOuterVentValve(open) }

// SetPumpEnabled off drives the duty to zero, which is the authoritative cut.
// On is left to SetPumpSpeed: raising the enable pin with no duty standing is
// what the actuator's asymmetric ordering exists to prevent.
func (h detachmentHW) SetPumpEnabled(on bool) error {
	if on {
		return nil
	}
	return h.valves.SetIntensity(0)
}

func (h detachmentHW) SetPumpSpeed(percent float64) error {
	return h.valves.SetIntensity(percent / 100.0)
}

// wireDetachment gives the anti-detachment monitor the machine, and wires
// every path by which an emergency stop can reach it.
//
// Two paths, both needed:
//
//   - the guardian's own stop callback, for a limit the guardian itself trips;
//   - the message bus, for a stop raised by anything else - the system monitor
//     stopping the machine for an unresponsive agent, or any future source.
//
// Missing either one leaves a 100Hz loop closing the vent that the stop just
// opened, and the loop wins. The monitor latches itself out on the first stop
// it hears, so hearing the same stop twice is harmless.
func wireDetachment(reader adc.Reader, valves valveMachine, bus *core.MessageBus) *safety.AntiDetachmentMonitor {
	m := safety.NewAntiDetachmentMonitor(detachmentHW{reader: reader, valves: valves})

	m.SetEmergencyStop(func(reason string) {
		log.Printf("anti-detachment raised an emergency stop: %s", reason)
		if bus == nil {
			return
		}
		msg := core.NewAgentMessage(core.MessageEmergencyStop, "anti_detachment").
			WithPayload(map[string]interface{}{
				"reason":      "seal_monitor_error",
				"description": reason,
			})
		_ = bus.Send(msg)
	})

	if bus != nil {
		const listener = "anti_detachment"
		bus.RegisterAgent(listener)
		bus.RegisterAgentHandler(listener, func(msg *core.AgentMessage) {
			if msg.Type != core.MessageEmergencyStop {
				return
			}
			if msg.Sender == listener {
				return // its own stop, already acted on
			}
			var body struct {
				Description string `json:"description"`
				Reason      string `json:"reason"`
			}
			_ = msg.GetPayload(&body)
			reason := body.Description
			if reason == "" {
				reason = body.Reason
			}
			if reason == "" {
				reason = "emergency stop from " + msg.Sender
			}
			m.OnEmergencyStop(reason)
		})
		bus.Subscribe(listener, core.MessageEmergencyStop)
	}

	return m
}
