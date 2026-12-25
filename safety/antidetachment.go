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
	// StateResealing is a progressive reseal sequence underway: up to three
	// attempts at rising pump power. StateSealLost is all of them failing.
	StateResealing
	StateSealLost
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
	case StateResealing:
		return "RESEALING"
	case StateSealLost:
		return "SEAL_LOST"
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

	// arousalLevel compensates the threshold for tissue engorgement. Nothing
	// sets it yet - the arousal analyst's sensors are not wired - so it stays
	// 0 and the threshold stays at the baseline. The compensation is ported
	// and inert rather than absent, so wiring a sensor is all it takes.
	arousalLevel float64
	// clitoralPressureRising is the reference's swelling indicator: rising
	// clitoral pressure explains an AVL drop physiologically. No sensor sets
	// it either.
	clitoralPressureRising bool

	// Progressive reseal recovery.
	resealAttempt     int
	successfulReseals int
	failedReseals     int
	resealAttemptFor  time.Duration
	resealCooldown    time.Duration
	resealRun         int // cancels a sequence that an emergency stop interrupted

	pressureRate float64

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
		resealAttemptFor:    time.Duration(limits.ResealAttemptDurationMs) * time.Millisecond,
		resealCooldown:      time.Duration(limits.ResealCooldownMs) * time.Millisecond,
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
	m.resealRun++ // abandon any reseal sequence in flight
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

	m.pressureRate = m.rateOfChangeLocked()

	current := m.state

	// A reseal sequence owns the machine while it runs, and a lost seal is
	// terminal. Neither may be walked back by the ladder below.
	if current == StateResealing || current == StateSealLost {
		m.mu.Unlock()
		return
	}

	// The threshold moves with arousal: swollen tissue lowers AVL pressure
	// without the seal failing. With no arousal sensor wired this is the
	// baseline.
	thr := adaptiveThreshold(m.detachmentThreshold, m.arousalLevel, m.hysteresis)
	next := current

	switch current {
	case StateAttached:
		if pressure < m.warningThreshold {
			next = StateWarning
		}
		if pressure < thr {
			next = StateDetachmentRisk
		}

	case StateWarning:
		if pressure > m.warningThreshold+m.hysteresis {
			next = StateAttached
		} else if pressure < thr {
			next = StateDetachmentRisk
		}

	case StateDetachmentRisk:
		if pressure > m.warningThreshold+m.hysteresis {
			next = StateAttached
		} else if pressure > thr+m.hysteresis {
			next = StateWarning
		} else if pressure < thr-m.hysteresis {
			next = StateDetached
		}

	case StateDetached:
		if pressure > thr+m.hysteresis {
			next = StateDetachmentRisk
		}

	case StateSystemError:
		// Only a manual reset leaves this state.
	}

	// Multi-path leak detection overrides the ladder upwards, never
	// downwards. A critical loss or a mechanically fast drop is a leak
	// however comfortable the absolute number looks: 55 mmHg is above the
	// threshold, but falling 15 mmHg in a tenth of a second is a cup coming
	// off, not a body.
	if current != StateSystemError {
		switch m.leakPathLocked(pressure) {
		case "critical_loss", "rapid_mechanical":
			if next < StateDetached {
				next = StateDetached
			}
		case "gradual_leak":
			if next < StateDetachmentRisk {
				next = StateDetachmentRisk
			}
		}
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
	case StateDetachmentRisk:
		if delay > 0 {
			time.Sleep(delay)
		}
		m.correct(target)
	case StateDetached:
		// A detached cup gets the progressive reseal, not an indefinite hold.
		// Three attempts at rising power and then the session ends; holding a
		// correction for ever was the behaviour this replaces.
		if delay > 0 {
			time.Sleep(delay)
		}
		m.startReseal()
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
	m.resealRun++ // abandon any reseal sequence in flight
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

// =============================================================================
// Adaptive threshold, multi-path leak detection and progressive reseal.
//
// Ported from AdaptiveSealMonitor, which the reference runs as a SEPARATE
// class alongside AntiDetachmentMonitor. These live on the one type here on
// purpose: two 100Hz loops both driving SOL1 and SOL2 would fight over the
// same two valves, and whichever wrote last would win. One monitor, one owner
// of the outer chamber.
// =============================================================================

// SetArousalLevel supplies the physiological compensation input, 0..1.
//
// Nothing calls this yet. The arousal analyst's sensors are not wired, so the
// level stays 0 and adaptiveThreshold returns the baseline unchanged. Ported
// inert rather than left out, so that wiring a sensor is the whole job.
func (m *AntiDetachmentMonitor) SetArousalLevel(level float64) {
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}
	m.mu.Lock()
	m.arousalLevel = level
	m.mu.Unlock()
}

// SetSwellingIndicator reports whether clitoral pressure is rising, which
// explains an AVL drop physiologically. No sensor sets this either.
func (m *AntiDetachmentMonitor) SetSwellingIndicator(rising bool) {
	m.mu.Lock()
	m.clitoralPressureRising = rising
	m.mu.Unlock()
}

// SetResealTimings overrides the per-attempt duration and the cooldown. The
// shipped values are 2s and 500ms, which makes a full three-attempt sequence
// six seconds; tests compress them.
func (m *AntiDetachmentMonitor) SetResealTimings(attempt, cooldown time.Duration) {
	m.mu.Lock()
	m.resealAttemptFor = attempt
	m.resealCooldown = cooldown
	m.mu.Unlock()
}

func (m *AntiDetachmentMonitor) ResealAttempts() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resealAttempt
}

func (m *AntiDetachmentMonitor) SuccessfulReseals() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.successfulReseals
}

func (m *AntiDetachmentMonitor) FailedReseals() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.failedReseals
}

// PressureRate is the fall in mmHg per 100ms over the recent history.
// Positive means vacuum is being lost.
func (m *AntiDetachmentMonitor) PressureRate() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pressureRate
}

// AdaptiveThreshold is the detachment threshold after arousal compensation.
func (m *AntiDetachmentMonitor) AdaptiveThreshold() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return adaptiveThreshold(m.detachmentThreshold, m.arousalLevel, m.hysteresis)
}

// adaptiveThreshold compensates the baseline for tissue engorgement.
//
//	threshold = baseline * (1 - arousal * ArousalCompensationFactor)
//
// Arousal swells tissue, which lowers AVL pressure without the seal failing,
// so the threshold drops to match and a normal arousal climb stops reading as
// a detachment. Below AdaptiveThresholdMinArousal there is no compensation at
// all, and the result never falls below the critical seal threshold plus the
// hysteresis: no amount of arousal may explain away a seal that is genuinely
// almost gone.
func adaptiveThreshold(baseline, arousal, hysteresis float64) float64 {
	if arousal < limits.AdaptiveThresholdMinArousal {
		return baseline
	}
	t := baseline * (1.0 - arousal*limits.ArousalCompensationFactor)

	floor := limits.CriticalSealThresholdMmHg + hysteresis
	if t < floor {
		return floor
	}
	return t
}

// rateOfChangeLocked is the fall across the recent window in mmHg per 100ms,
// as a LEAST-SQUARES SLOPE over every sample in it. Positive means vacuum is
// being lost. Called with m.mu held.
//
// The reference computes this as (oldest - newest) / window: a two-point
// difference that reads only the ends and ignores the eight samples between.
// That makes a single bad reading at either end the answer outright. Measured
// on a flat 65 mmHg signal with one 6 mmHg dropout on the newest sample, the
// two-point form reports 6.67 mmHg/100ms against a 5.0 threshold - so one
// glitched sample starts a reseal sequence: vent closed, pump to 50%, then
// 70%, then 90%.
//
// A fitted slope spreads that same spike across the whole window and reports
// 3.27, which does not trip, while a real cliff reports 70.6 and a genuine
// fast ramp still trips. The calibration is unchanged for a clean fall: a
// steady 0.5 mmHg per sample reads 5.0 either way.
//
// This is a deliberate divergence from the reference, not a porting slip.
// Physiology is riding on this signal - a pulse modulates chamber pressure
// every heartbeat, and that is the same measurement an air plethysmograph
// makes - so the estimator has to be able to tell a noisy sample from a cup
// coming off.
func (m *AntiDetachmentMonitor) rateOfChangeLocked() float64 {
	n := len(m.pressureHistory)
	if n < 2 {
		return 0
	}
	count := limits.PressureHistorySize
	if n < count {
		count = n
	}
	window := m.pressureHistory[n-count:]

	// Least-squares slope in mmHg per sample.
	meanIdx := float64(count-1) / 2.0
	meanVal := 0.0
	for _, v := range window {
		meanVal += v
	}
	meanVal /= float64(count)

	var num, den float64
	for i, v := range window {
		d := float64(i) - meanIdx
		num += d * (v - meanVal)
		den += d * d
	}
	if den == 0 {
		return 0
	}
	slopePerSample := num / den

	// Convert to mmHg per 100ms. Falling pressure is a negative slope and a
	// POSITIVE rate, which is the sign the leak check expects.
	samplesPer100ms := float64(limits.AntiDetachmentMonitoringRateHz) / 10.0
	return -slopePerSample * samplesPer100ms
}

// leakPath classifies a reading, in the reference's priority order. Called
// with m.mu held.
func (m *AntiDetachmentMonitor) leakPathLocked(pressure float64) string {
	// Path 3 first: below the absolute minimum it is a leak whatever the
	// physiological state claims.
	if pressure < limits.CriticalSealThresholdMmHg {
		return "critical_loss"
	}

	// Path 1: a fast drop is mechanical. Physiology changes slowly.
	if m.pressureRate > limits.RapidLeakRateThreshold {
		return "rapid_mechanical"
	}

	// Path 2: below the adaptive threshold with no swelling to explain it.
	if pressure < adaptiveThreshold(m.detachmentThreshold, m.arousalLevel, m.hysteresis) {
		if m.clitoralPressureRising && m.arousalLevel > limits.AdaptiveThresholdMinArousal {
			return "" // swelling explains it
		}
		return "gradual_leak"
	}
	return ""
}

// resealPower is the pump power for an attempt: base plus the attempt number
// times the increment, capped. The reference increments its counter before
// this calculation, so attempt 1 is 50%, 2 is 70% and 3 is 90%.
func resealPower(attempt int) float64 {
	p := limits.ResealBasePumpPower + float64(attempt)*limits.ResealPowerIncrement
	if p > limits.ResealMaxPumpPower {
		p = limits.ResealMaxPumpPower
	}
	return p
}

// startReseal begins the progressive reseal sequence on its own goroutine.
func (m *AntiDetachmentMonitor) startReseal() {
	m.mu.Lock()
	if m.stopped || m.state == StateResealing || m.state == StateSealLost {
		m.mu.Unlock()
		return
	}
	m.state = StateResealing
	m.resealAttempt = 0
	m.resealRun++
	run := m.resealRun
	m.mu.Unlock()

	go m.resealSequence(run)
}

// resealSequence runs up to MaxResealAttempts attempts at rising power,
// checking the seal after each.
//
// run guards against a sequence outliving its reason: an emergency stop or a
// Stop() bumps resealRun, and a sequence whose run no longer matches gives up
// without touching the machine.
func (m *AntiDetachmentMonitor) resealSequence(run int) {
	for {
		m.mu.Lock()
		if m.stopped || m.resealRun != run {
			m.mu.Unlock()
			return
		}
		m.resealAttempt++
		attempt := m.resealAttempt
		if attempt > limits.MaxResealAttempts {
			m.mu.Unlock()
			m.loseSeal(attempt - 1)
			return
		}
		power := resealPower(attempt)
		wait := m.resealAttemptFor
		m.mu.Unlock()

		log.Printf("anti-detachment: reseal attempt %d of %d at %.0f%% power",
			attempt, limits.MaxResealAttempts, power*100)

		// Close the vent and drive the pump for this attempt.
		m.applyReseal(power)

		time.Sleep(wait)

		m.mu.Lock()
		if m.stopped || m.resealRun != run {
			m.mu.Unlock()
			return
		}
		cooldown := m.resealCooldown
		m.mu.Unlock()

		if m.resealSucceeded() {
			m.mu.Lock()
			if m.stopped || m.resealRun != run {
				m.mu.Unlock()
				return
			}
			m.successfulReseals++
			m.mu.Unlock()

			log.Printf("anti-detachment: reseal successful after %d attempt(s)", attempt)
			time.Sleep(cooldown)

			m.mu.Lock()
			if m.stopped || m.resealRun != run {
				m.mu.Unlock()
				return
			}
			m.mu.Unlock()

			// RELEASE FIRST, THEN SAY ATTACHED.
			//
			// The seal is back, so the correction comes off and the vent
			// reopens; nothing else would put it back. The order matters:
			// setting the state first meant ATTACHED was observable while the
			// vent was still shut and the pump still running, so anything
			// watching the state - including the test that caught this -
			// could read "normal" off a machine that was still being driven.
			m.release()

			m.mu.Lock()
			if m.stopped || m.resealRun != run {
				m.mu.Unlock()
				return
			}
			m.state = StateAttached
			m.mu.Unlock()
			return
		}
	}
}

// resealSucceeded re-reads the sensor: the seal is back when pressure is above
// the adaptive threshold with the hysteresis margin on top.
func (m *AntiDetachmentMonitor) resealSucceeded() bool {
	pressure, err := m.hw.ReadAVLPressure()
	if err != nil || !limits.IsValidPressure(pressure) {
		return false
	}

	m.mu.Lock()
	want := adaptiveThreshold(m.detachmentThreshold, m.arousalLevel, m.hysteresis) + m.hysteresis
	m.currentAVL = pressure
	m.mu.Unlock()

	return pressure >= want
}

// applyReseal closes the vent and sets the pump to this attempt's power.
func (m *AntiDetachmentMonitor) applyReseal(power float64) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.correcting = true
	m.mu.Unlock()

	keep := func(what string, err error) {
		if err != nil {
			log.Printf("anti-detachment: %s failed: %v", what, err)
		}
	}
	keep("open vacuum valve", m.hw.SetVacuumValve(true))
	keep("close vent valve", m.hw.SetVentValve(false))
	keep("enable pump", m.hw.SetPumpEnabled(true))
	keep("set pump speed", m.hw.SetPumpSpeed(power*100.0))
}

// loseSeal is the end of the road: every attempt failed, so the session ends.
//
// The reference calls this terminateSession, and it does three things in this
// order - latch SEAL_LOST, release the machine, raise the emergency stop. The
// release comes before the stop so the vent is already open by the time
// anything else reacts.
func (m *AntiDetachmentMonitor) loseSeal(attempts int) {
	m.mu.Lock()
	if m.state == StateSealLost {
		m.mu.Unlock()
		return
	}
	m.state = StateSealLost
	m.failedReseals++
	m.resealAttempt = attempts
	stop := m.emergencyStop
	m.mu.Unlock()

	log.Printf("anti-detachment: SEAL LOST after %d failed reseal attempts", attempts)
	m.release()

	if stop != nil {
		stop("seal integrity could not be restored after maximum reseal attempts")
	}
}
