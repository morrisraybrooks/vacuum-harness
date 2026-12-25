// Package adc reads the MCP3008 analogue-to-digital converter that carries the
// vacuum controller's pressure sensors.
//
// The conversion math is ported from /home/morris/apps/src/hardware/MCP3008.cpp
// (sensorVolts and pressureFromRaw). One behaviour there is load-bearing and
// easy to lose: a pressure channel pinned at the top of its range returns -1.0,
// not a pressure. Callers must treat a negative result as a sensor fault. A
// naive comparison against a limit reads -1.0 as "safely low", which is the
// exact opposite of what a pinned sensor means.
package adc

// Converter constants, copied from MCP3008.h and MCP3008.cpp.
const (
	// ReferenceVoltage is the ADC reference, in volts. (MCP3008.cpp line 15)
	ReferenceVoltage = 3.3
	// Resolution is the number of ADC levels: 10-bit. (MCP3008.cpp line 16)
	Resolution = 1024
	// PressureDividerRatio is the resistor divider in front of the pressure
	// channels, which the conversion undoes. (MCP3008.h line 43)
	PressureDividerRatio = 20.0 / 30.0
	// RailRaw is the raw count at or above which a pressure channel is treated
	// as pinned at the rail rather than reporting a vacuum. (MCP3008.h line 45)
	RailRaw uint16 = 1020
	// DefaultSlopeMmHgPerVolt converts sensor volts to mmHg. (MCP3008.cpp line 21)
	DefaultSlopeMmHgPerVolt = 16.67
	// DefaultOffsetMmHg zeroes the sensor at 0.2 V. (MCP3008.cpp line 22)
	DefaultOffsetMmHg = -3.33
)

// Channels carrying pressure sensors.
const (
	// OuterSealChannel is the outer V-seal chamber. (SensorInterface.h line 128)
	// The shell: the zone that holds the cup on, watched by the
	// anti-detachment monitor.
	OuterSealChannel = 0

	// TankChannel is the vacuum reservoir.
	//
	// Named for the dual-zone design, where the tank is what makes two zones
	// from one pump: the pump charges it and the valves meter it out. Until
	// now it was watched by cmd/estop as a bare 1 and used by nothing else.
	TankChannel = 1

	// InnerChannel is the clitoral cylinder — the insert, the half of the cup
	// that stimulates.
	//
	// This is also the sensor AntiDetachmentMonitor.SetSwellingIndicator has
	// been waiting for since the port. Without it a rising insert pressure and
	// a failing seal are the same reading on the shell, so the monitor cannot
	// tell a person swelling from a cup slipping off.
	InnerChannel = 2
	// ChannelCount is the number of channels an MCP3008 has.
	ChannelCount = 8
)

// IsPressureChannel reports whether a channel sits behind the pressure divider
// and is subject to the rail-pinned rule. Channels 0-2 are pressure sensors.
func IsPressureChannel(channel int) bool {
	return channel >= 0 && channel <= 2
}

// IsValidChannel reports whether channel exists on an MCP3008.
func IsValidChannel(channel int) bool {
	return channel >= 0 && channel < ChannelCount
}

// SensorVolts converts a raw count to the voltage at the sensor, undoing the
// resistor divider on pressure channels.
func SensorVolts(channel int, raw uint16) float64 {
	adcVolts := float64(raw) * ReferenceVoltage / float64(Resolution)
	if IsPressureChannel(channel) {
		return adcVolts / PressureDividerRatio
	}
	return adcVolts
}

// PressureFromRaw converts a raw count to mmHg.
//
// It returns -1.0 when a pressure channel is pinned at the rail: that is a
// sensor fault, not a low pressure, and callers must not compare it against a
// pressure limit. Otherwise the result is clamped at zero.
func PressureFromRaw(channel int, raw uint16, slope, offset float64) float64 {
	if IsPressureChannel(channel) && raw >= RailRaw {
		return -1.0
	}
	p := SensorVolts(channel, raw)*slope + offset
	if p < 0 {
		return 0
	}
	return p
}
