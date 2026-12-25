// AntiDetachmentMonitor is a port of the C++ AntiDetachmentMonitor at
// /home/morris/apps/src/safety/AntiDetachmentMonitor.cpp, which the reference
// implementation calls "the most critical safety feature of the vacuum
// controller". Ported as written, deliberately: retuning any of this is a
// separate decision, not something that happens during a port.
//
// # WHAT IT DOES, PLAINLY
//
// It watches the Applied Vacuum Line and, when the seal starts failing, runs
// the pump, opens the vacuum valve and CLOSES THE VENT VALVE. It grips harder
// and shuts the escape path. That is the reference behaviour and it is what
// this port reproduces.
//
// On one pressure sensor a cup that is slipping off and a person pulling away
// are the same reading - vacuum falling towards atmosphere - and this responds
// to both the same way. The thing that keeps that from being a trap is
// OnEmergencyStop: an emergency stop from ANY component stops the loop and
// releases the correction. Without it a 100Hz loop closing the vent would race
// a one-shot emergency stop opening it, and the loop would win. That handler
// is load-bearing, not housekeeping.
package safety

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/safety/limits"
)

// DetachmentState mirrors the reference enum. Unlike core.SafetyLevel these
// count UP with severity.
type DetachmentState int

const (
	StateAttached DetachmentState = iota
	StateWarning
	StateDetachmentRisk
	StateDetached
	StateSystemError
)

func (s DetachmentState) String() string {
	switch s {
	case StateAttached:
		return "ATTACHED"
	case StateWarning:
		return "WARNING"
	case StateDetachmentRisk:
		return "DETACHMENT_RISK"
	case StateDetached:
		return "DETACHED"
	case StateSystemError:
		return "SYSTEM_ERROR"
	}
	return "UNKNOWN"
}

// DetachmentHardware is the outer chamber: the AVL sensor, the vacuum valve
// (SOL1), the vent valve (SOL2) and the pump. These are the five calls the
// reference makes.
type DetachmentHardware interface {
	ReadAVLPressure() (float64, error)
	SetVacuumValve(open bool) error
	SetVentValve(open bool) error
	SetPumpEnabled(on bool) error
	SetPumpSpeed(percent float64) error
}

// AntiDetachmentMonitor watches the seal and corrects it.
type AntiDetachmentMonitor struct {
	hw DetachmentHardware

	mu sync.Mutex

	state      DetachmentState
	monitoring bool
	paused     bool
	// stopped latches an emergency stop: once set, no reading may act on the
	// machine again until Start() is called afresh.
	stopped bool

	detachmentThreshold float64
	warningThreshold    float64
	hysteresis          float64
	maxVacuumIncrease   float64
	responseDelay       time.Duration

	correcting        bool
	currentAVL        float64
	consecutiveErrors int
	pressureHistory   []float64

	detachmentEvents int
	warningEvents    int

	emergencyStop func(reason string)
	stopLoop      chan struct{}
}

// NewAntiDetachmentMonitor builds a monitor on the reference defaults.
func NewAntiDetachmentMonitor(hw DetachmentHardware) *AntiDetachmentMonitor {
	return &AntiDetachmentMonitor{
		hw:                  hw,
		state:               StateAttached,
		detachmentThreshold: limits.DefaultDetachmentThresholdMmHg,
		warningThreshold:    limits.WarningThresholdMmHg,
		hysteresis:          limits.DefaultHysteresisMmHg,
		maxVacuumIncrease:   limits.MaxVacuumIncreasePercent,
		responseDelay:       time.Duration(limits.AntiDetachmentResponseDelayMs) * time.Millisecond,
		pressureHistory:     make([]float64, 0, limits.PressureHistorySize),
	}
}

// SetEmergencyStop installs the callback used when the monitor itself has to
// raise one. It does NOT make the monitor listen for others' stops: for that,
// the owner calls OnEmergencyStop.
func (m *AntiDetachmentMonitor) SetEmergencyStop(f func(reason string)) {
	m.mu.Lock()
	m.emergencyStop = f
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) SetResponseDelay(d time.Duration) {
	m.mu.Lock()
	m.responseDelay = d
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) SetThreshold(mmHg float64) {
	m.mu.Lock()
	m.detachmentThreshold = mmHg
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) SetWarningThreshold(mmHg float64) {
	m.mu.Lock()
	m.warningThreshold = mmHg
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) SetHysteresis(mmHg float64) {
	m.mu.Lock()
	m.hysteresis = mmHg
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) State() DetachmentState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *AntiDetachmentMonitor) IsMonitoring() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.monitoring
}

func (m *AntiDetachmentMonitor) CurrentAVLPressure() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.currentAVL
}

func (m *AntiDetachmentMonitor) DetachmentEvents() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.detachmentEvents
}

func (m *AntiDetachmentMonitor) WarningEvents() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.warningEvents
}

// Start begins monitoring at the reference rate.
func (m *AntiDetachmentMonitor) Start() error {
	m.mu.Lock()
	if m.monitoring {
		m.mu.Unlock()
		return nil
	}
	if m.hw == nil {
		m.mu.Unlock()
		return fmt.Errorf("safety: anti-detachment has no hardware")
	}
	m.monitoring = true
	m.paused = false
	m.stopped = false
	stop := make(chan struct{})
	m.stopLoop = stop
	interval := time.Second / time.Duration(limits.AntiDetachmentMonitoringRateHz)
	m.mu.Unlock()

	go m.loop(stop, interval)
	return nil
}

// Stop ends monitoring and releases any correction, leaving the machine vented.
func (m *AntiDetachmentMonitor) Stop() error {
	m.mu.Lock()
	m.monitoring = false
	if m.stopLoop != nil {
		close(m.stopLoop)
		m.stopLoop = nil
	}
	m.mu.Unlock()

	m.release()
	return nil
}

func (m *AntiDetachmentMonitor) Pause() {
	m.mu.Lock()
	m.paused = true
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) Resume() {
	m.mu.Lock()
	m.paused = false
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) loop(stop <-chan struct{}, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			m.pollOnce()
		}
	}
}

// pollOnce reads the sensor and processes it, exactly as the reference
// performMonitoringCycle does.
func (m *AntiDetachmentMonitor) pollOnce() {
	m.mu.Lock()
	skip := !m.monitoring && !m.testingUnstarted() || m.paused || m.state == StateSystemError
	m.mu.Unlock()
	if skip {
		return
	}

	pressure, err := m.hw.ReadAVLPressure()
	if err != nil || !limits.IsValidPressure(pressure) {
		m.mu.Lock()
		m.consecutiveErrors++
		tooMany := m.consecutiveErrors >= limits.MaxConsecutiveErrors
		m.mu.Unlock()
		if tooMany {
			reason := "anti-detachment: too many consecutive invalid pressure readings"
			if err != nil {
				reason = fmt.Sprintf("anti-detachment: sensor read failed %d times: %v",
					limits.MaxConsecutiveErrors, err)
			}
			m.forceSystemError(reason)
		}
		return
	}

	m.mu.Lock()
	m.consecutiveErrors = 0
	m.mu.Unlock()

	m.ProcessReading(pressure)
}

// testingUnstarted lets pollOnce run on a monitor that was never Start()ed,
// which is how the sensor-failure tests drive it one cycle at a time. Called
// with m.mu held.
func (m *AntiDetachmentMonitor) testingUnstarted() bool {
	return m.stopLoop == nil && !m.stopped
}

// ProcessReading runs one reading through the state machine. Public because
// the reference exposes processAVLReading, and because driving the ladder a
// reading at a time is the only way to test it without racing a 100Hz clock.
func (m *AntiDetachmentMonitor) ProcessReading(pressure float64) {
	m.mu.Lock()

	// An emergency stop latches the monitor out of the machine entirely. A
	// later reading must not re-close the vent that the stop just opened.
	if m.stopped {
		m.mu.Unlock()
		return
	}

	m.currentAVL = pressure
	m.pressureHistory = append(m.pressureHistory, pressure)
	if len(m.pressureHistory) > limits.PressureHistorySize {
		m.pressureHistory = m.pressureHistory[1:]
	}

	current := m.state
	next := current

	switch current {
	case StateAttached:
		if pressure < m.warningThreshold {
			next = StateWarning
		}
		if pressure < m.detachmentThreshold {
			next = StateDetachmentRisk
		}

	case StateWarning:
		if pressure > m.warningThreshold+m.hysteresis {
			next = StateAttached
		} else if pressure < m.detachmentThreshold {
			next = StateDetachmentRisk
		}

	case StateDetachmentRisk:
		if pressure > m.warningThreshold+m.hysteresis {
			next = StateAttached
		} else if pressure > m.detachmentThreshold+m.hysteresis {
			next = StateWarning
		} else if pressure < m.detachmentThreshold-m.hysteresis {
			next = StateDetached
		}

	case StateDetached:
		if pressure > m.detachmentThreshold+m.hysteresis {
			next = StateDetachmentRisk
		}

	case StateSystemError:
		// Only a manual reset leaves this state.
	}

	if next == current {
		m.mu.Unlock()
		return
	}

	m.state = next
	switch next {
	case StateWarning:
		m.warningEvents++
	case StateDetachmentRisk, StateDetached:
		m.detachmentEvents++
	}
	target := targetVacuum(pressure, m.detachmentThreshold, m.maxVacuumIncrease)
	delay := m.responseDelay
	wasCorrecting := m.correcting
	m.mu.Unlock()

	log.Printf("anti-detachment: %v -> %v at %.1f mmHg", current, next, pressure)

	switch next {
	case StateDetachmentRisk, StateDetached:
		if delay > 0 {
			time.Sleep(delay)
		}
		m.correct(target)
	case StateAttached:
		if wasCorrecting {
			m.release()
		}
	}
}

// targetVacuum is the reference calculateTargetVacuum: close the deficit with
// a 20% margin, capped by the configured maximum increase, and never above the
// stimulation ceiling.
func targetVacuum(current, threshold, maxIncreasePercent float64) float64 {
	deficit := threshold - current
	maxIncrease := threshold * (maxIncreasePercent / 100.0)

	increase := deficit * 1.2
	if increase > maxIncrease {
		increase = maxIncrease
	}
	target := current + increase

	if target > limits.MaxPressureStimulationMmHg {
		target = limits.MaxPressureStimulationMmHg
	}
	return target
}

// correct applies the reference vacuum correction: pump on at a speed
// proportional to the target, vacuum valve open, VENT VALVE CLOSED.
func (m *AntiDetachmentMonitor) correct(target float64) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.correcting = true
	m.mu.Unlock()

	speed := target / limits.MaxPressureStimulationMmHg * 100.0
	if speed < 0 {
		speed = 0
	}
	if speed > 100 {
		speed = 100
	}

	keep := func(what string, err error) {
		if err != nil {
			log.Printf("anti-detachment: %s failed: %v", what, err)
		}
	}
	keep("open vacuum valve", m.hw.SetVacuumValve(true))
	keep("close vent valve", m.hw.SetVentValve(false))
	keep("enable pump", m.hw.SetPumpEnabled(true))
	keep("set pump speed", m.hw.SetPumpSpeed(speed))

	log.Printf("anti-detachment: correction applied, target %.1f mmHg, pump %.0f%%", target, speed)
}

// release undoes the correction and REOPENS THE VENT. Nothing else in the
// system would put it back.
func (m *AntiDetachmentMonitor) release() {
	m.mu.Lock()
	if !m.correcting {
		m.mu.Unlock()
		return
	}
	m.correcting = false
	m.mu.Unlock()

	keep := func(what string, err error) {
		if err != nil {
			log.Printf("anti-detachment: %s failed: %v", what, err)
		}
	}
	// Pump down first, then open the vent: stopping the source before opening
	// the path is the same ordering the full vent uses.
	keep("set pump speed", m.hw.SetPumpSpeed(0))
	keep("disable pump", m.hw.SetPumpEnabled(false))
	keep("close vacuum valve", m.hw.SetVacuumValve(false))
	keep("open vent valve", m.hw.SetVentValve(true))

	log.Printf("anti-detachment: correction released, vent reopened")
}

// forceSystemError latches SYSTEM_ERROR and raises an emergency stop, as the
// reference onStateTransition does.
func (m *AntiDetachmentMonitor) forceSystemError(reason string) {
	m.mu.Lock()
	if m.state == StateSystemError {
		m.mu.Unlock()
		return
	}
	m.state = StateSystemError
	stop := m.emergencyStop
	m.mu.Unlock()

	log.Printf("anti-detachment: SYSTEM_ERROR: %s", reason)
	m.release()
	if stop != nil {
		stop(reason)
	}
}

// ResetSystemError clears the latch. Manual, as in the reference.
func (m *AntiDetachmentMonitor) ResetSystemError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != StateSystemError {
		return nil
	}
	m.state = StateAttached
	m.consecutiveErrors = 0
	return nil
}

// OnEmergencyStop is what makes the rest of this safe to run.
//
// Called when ANY component raises an emergency stop. It stops monitoring and
// releases the correction, so the 100Hz loop cannot keep closing the vent that
// the stop just opened. The monitor stays latched out until Start() is called
// again: recovery is deliberate, never automatic.
func (m *AntiDetachmentMonitor) OnEmergencyStop(reason string) {
	log.Printf("anti-detachment: standing down for emergency stop: %s", reason)

	m.mu.Lock()
	m.monitoring = false
	if m.stopLoop != nil {
		close(m.stopLoop)
		m.stopLoop = nil
	}
	m.mu.Unlock()

	m.release()

	m.mu.Lock()
	m.stopped = true
	m.mu.Unlock()
}
