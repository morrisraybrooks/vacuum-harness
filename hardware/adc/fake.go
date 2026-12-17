package adc

import (
	"fmt"
	"sync"
)

// FakeReader is an in-memory Reader for tests. It is safe for concurrent use.
type FakeReader struct {
	mu     sync.Mutex
	raw    map[int]uint16
	errs   map[int]error
	cal    Calibration
	closed bool
}

// NewFakeReader returns a FakeReader with every channel reading zero and the
// default calibration.
func NewFakeReader() *FakeReader {
	return &FakeReader{
		raw:  make(map[int]uint16),
		errs: make(map[int]error),
		cal:  DefaultCalibration(),
	}
}

// SetRaw sets the raw count a channel will report.
func (r *FakeReader) SetRaw(channel int, raw uint16) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.raw[channel] = raw
}

// SetPressure sets a channel's raw count so that ReadPressure returns
// approximately mmHg, for tests that think in pressure rather than counts.
func (r *FakeReader) SetPressure(channel int, mmHg float64) {
	r.mu.Lock()
	cal := r.cal
	r.mu.Unlock()

	volts := (mmHg - cal.Offset) / cal.Slope
	adcVolts := volts
	if IsPressureChannel(channel) {
		adcVolts = volts * PressureDividerRatio
	}
	raw := adcVolts * float64(Resolution) / ReferenceVoltage
	if raw < 0 {
		raw = 0
	}
	r.SetRaw(channel, uint16(raw))
}

// SetCalibration replaces the conversion used by ReadPressure.
//
// Needed to exercise the over-pressure trip: with the default calibration the
// ADC rails at about 78.8 mmHg, below the 80 mmHg emergency stop threshold, so
// no raw count produces a reading at or above the limit.
func (r *FakeReader) SetCalibration(c Calibration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cal = c
}

// MaxRepresentablePressure returns the highest pressure a channel can report
// before it pins at the rail, under calibration c.
func MaxRepresentablePressure(channel int, c Calibration) float64 {
	if !IsPressureChannel(channel) {
		return PressureFromRaw(channel, uint16(Resolution-1), c.Slope, c.Offset)
	}
	return PressureFromRaw(channel, RailRaw-1, c.Slope, c.Offset)
}

// SetError makes reads on a channel return err. Pass nil to clear it.
func (r *FakeReader) SetError(channel int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil {
		delete(r.errs, channel)
		return
	}
	r.errs[channel] = err
}

// ReadRaw implements Reader.
func (r *FakeReader) ReadRaw(channel int) (uint16, error) {
	if err := checkChannel(channel); err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return 0, fmt.Errorf("adc: reader is closed")
	}
	if err := r.errs[channel]; err != nil {
		return 0, fmt.Errorf("adc: read channel %d: %w", channel, err)
	}
	return r.raw[channel], nil
}

// ReadPressure implements Reader.
func (r *FakeReader) ReadPressure(channel int) (float64, error) {
	raw, err := r.ReadRaw(channel)
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	cal := r.cal
	r.mu.Unlock()
	return PressureFromRaw(channel, raw, cal.Slope, cal.Offset), nil
}

// Close implements Reader.
func (r *FakeReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	return nil
}
