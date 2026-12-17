package estop

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety/limits"
)

// PressureMonitor watches one pressure channel and trips a Latch when the
// reading reaches the emergency stop threshold, or when the sensor stops
// producing readings that can be believed.
//
// Three things count as a fault rather than a pressure, and each one trips:
//
//   - A negative reading. PressureFromRaw returns -1.0 for a sensor pinned at
//     the top rail. Comparing that against the limit would read as "safely
//     low", which is the opposite of what a pinned sensor means.
//   - A reading above MaxValidPressure. The sensor cannot physically report it,
//     so the reading is wrong, and a wrong pressure reading is not safe.
//   - MaxConsecutiveErrors failed reads in a row. A sensor that stopped
//     answering is not a sensor reporting a safe pressure.
type PressureMonitor struct {
	reader  adc.Reader
	channel int
	latch   *Latch
	period  time.Duration

	mu       sync.Mutex
	last     float64
	lastAt   time.Time
	errCount int
}

// NewPressureMonitor returns a monitor polling channel at rateHz.
// A non-positive rate uses limits.CriticalPhaseMonitoringRateHz.
func NewPressureMonitor(r adc.Reader, channel int, l *Latch, rateHz int) *PressureMonitor {
	if rateHz <= 0 {
		rateHz = limits.CriticalPhaseMonitoringRateHz
	}
	return &PressureMonitor{
		reader:  r,
		channel: channel,
		latch:   l,
		period:  time.Second / time.Duration(rateHz),
	}
}

// Last returns the most recent valid reading and when it was taken.
func (m *PressureMonitor) Last() (float64, time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last, m.lastAt
}

// Errors returns the number of consecutive failed reads.
func (m *PressureMonitor) Errors() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.errCount
}

// Run polls until ctx is done. It returns nil on cancellation.
func (m *PressureMonitor) Run(ctx context.Context) error {
	t := time.NewTicker(m.period)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			m.step()
		}
	}
}

func (m *PressureMonitor) step() {
	p, err := m.reader.ReadPressure(m.channel)

	if err != nil {
		m.mu.Lock()
		m.errCount++
		count := m.errCount
		m.mu.Unlock()
		if count >= limits.MaxConsecutiveErrors {
			_ = m.latch.Trigger(ReasonSensorFault,
				fmt.Sprintf("pressure channel %d unreadable: %d consecutive errors: %v",
					m.channel, count, err))
		}
		return
	}

	m.mu.Lock()
	m.errCount = 0
	m.mu.Unlock()

	// A negative reading means the sensor is pinned at the rail. It is not a
	// low pressure and must never be compared against the limit.
	if p < limits.MinValidPressure {
		_ = m.latch.Trigger(ReasonSensorFault,
			fmt.Sprintf("pressure channel %d pinned at rail (reading %.2f)", m.channel, p))
		return
	}
	if p > limits.MaxValidPressure {
		_ = m.latch.Trigger(ReasonSensorFault,
			fmt.Sprintf("pressure channel %d read %.2f mmHg, above the %.1f mmHg sensor range",
				m.channel, p, limits.MaxValidPressure))
		return
	}

	m.mu.Lock()
	m.last = p
	m.lastAt = time.Now()
	m.mu.Unlock()

	if p >= limits.EmergencyStopPressureMmHg {
		_ = m.latch.Trigger(ReasonOverPressure,
			fmt.Sprintf("pressure %.2f mmHg at or above the %.1f mmHg limit",
				p, limits.EmergencyStopPressureMmHg))
	}
}
