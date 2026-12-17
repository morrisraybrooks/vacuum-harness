package adc

import "fmt"

// Reader reads channels on the MCP3008.
//
// Implementations must serialise access: one converter on one SPI bus cannot
// serve two concurrent transfers, and the pressure monitor polls at 200 Hz
// while the reset handler reads on demand.
type Reader interface {
	// ReadRaw returns the raw 10-bit count for a channel.
	ReadRaw(channel int) (uint16, error)
	// ReadPressure returns mmHg for a channel. A negative result means the
	// sensor is pinned at the rail and the reading is a fault, not a pressure.
	ReadPressure(channel int) (float64, error)
	// Close releases the underlying device.
	Close() error
}

// Calibration is the per-channel conversion from sensor volts to mmHg.
type Calibration struct {
	Slope  float64
	Offset float64
}

// DefaultCalibration is the conversion the C++ implementation shipped with.
func DefaultCalibration() Calibration {
	return Calibration{Slope: DefaultSlopeMmHgPerVolt, Offset: DefaultOffsetMmHg}
}

func checkChannel(channel int) error {
	if !IsValidChannel(channel) {
		return fmt.Errorf("adc: channel %d out of range 0-%d", channel, ChannelCount-1)
	}
	return nil
}
