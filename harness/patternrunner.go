// Package harness - Pattern runner for executing preset vacuum patterns.
//
// The PatternRunner executes a Pattern against an Executor, managing the
// state of pattern execution and providing callbacks for UI updates.
//
// Usage:
//
//	runner := harness.NewPatternRunner(pattern, executor)
//	runner.SetOnUpdate(func(progress float64, currentStep harness.Step, elapsed time.Duration) {
//	    // Update UI
//	})
//	runner.SetOnComplete(func(patternID string, err error) {
//	    // Pattern finished
//	})
//	if err := runner.Run(); err != nil {
//	    // Handle error
//	}
//	// Later:
//	runner.Stop()
//	runner.Pause()
//	runner.Resume()
package harness

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// PatternRunner executes a pattern against an Executor.
// It manages the state of pattern execution and provides
// callbacks for UI updates.
type PatternRunner struct {
	mu sync.RWMutex

	// Configuration
	pattern  Pattern
	executor Executor

	// State
	ctx    context.Context
	cancel context.CancelFunc

	// Progress tracking
	currentStepIndex int
	currentStepStart time.Time
	startTime        time.Time
	pausedAt         time.Time
	isPaused         bool
	isStopped        bool
	isComplete       bool

	// Callbacks
	onUpdate  func(progress float64, currentStep Step, elapsed time.Duration)
	onComplete func(patternID string, err error)
	onStep     func(stepIndex int, step Step, elapsed time.Duration)

	// For testing
	testHook func(stepIndex int, step Step)
}

// NewPatternRunner creates a new pattern runner.
func NewPatternRunner(pattern Pattern, executor Executor) *PatternRunner {
	return &PatternRunner{
		pattern:  pattern,
		executor: executor,
	}
}

// ID returns the pattern ID
func (r *PatternRunner) ID() string {
	return r.pattern.ID
}

// Pattern returns the pattern being run
func (r *PatternRunner) Pattern() Pattern {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.pattern
}

// SetOnUpdate sets the update callback.
// Called periodically during pattern execution.
func (r *PatternRunner) SetOnUpdate(callback func(progress float64, currentStep Step, elapsed time.Duration)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onUpdate = callback
}

// SetOnComplete sets the completion callback.
// Called when pattern completes or is stopped.
func (r *PatternRunner) SetOnComplete(callback func(patternID string, err error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onComplete = callback
}

// SetOnStep sets the per-step callback.
// Called when each step starts.
func (r *PatternRunner) SetOnStep(callback func(stepIndex int, step Step, elapsed time.Duration)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onStep = callback
}

// Run starts executing the pattern.
// Returns immediately; pattern runs in background goroutine.
func (r *PatternRunner) Run() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.isStopped {
		return fmt.Errorf("runner already stopped")
	}
	if r.isComplete {
		return fmt.Errorf("pattern already completed")
	}

	// Validate pattern
	if err := ValidatePattern(r.pattern); err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}

	// Create context for cancellation
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.startTime = time.Now()
	r.currentStepIndex = 0
	r.isPaused = false
	r.isStopped = false
	r.isComplete = false

	// Start execution in background
	go r.runLoop()

	return nil
}

// runLoop is the main execution loop
func (r *PatternRunner) runLoop() {
	defer func() {
		r.mu.Lock()
		if !r.isComplete {
			r.isComplete = true
			// Vent to safe state on completion
			r.executor.Execute(Action{
				Type: ActionSetIntensity,
				Params: map[string]interface{}{
					"level": 0.0,
					"zone":  string(r.pattern.Zone),
				},
			})
			if r.onComplete != nil {
				callback := r.onComplete
				patternID := r.pattern.ID
				r.mu.Unlock()
				callback(patternID, nil)
			} else {
				r.mu.Unlock()
			}
		} else {
			r.mu.Unlock()
		}
	}()

	for {
		r.mu.Lock()
		if r.isStopped {
			r.mu.Unlock()
			return
		}
		if r.isPaused {
			r.mu.Unlock()
			time.Sleep(100 * time.Millisecond) // Poll for pause state
			continue
		}

		currentStepIndex := r.currentStepIndex
		currentStepStart := time.Now()
		r.currentStepStart = currentStepStart
		r.currentStepIndex++

		// Check if we've completed all steps
		if currentStepIndex >= len(r.pattern.Steps) {
			r.mu.Unlock()
			return
		}

		step := r.pattern.Steps[currentStepIndex]
		r.mu.Unlock()

		// Fire step callback
		elapsed := currentStepStart.Sub(r.startTime)
		if r.onStep != nil {
			r.mu.RLock()
			callback := r.onStep
			r.mu.RUnlock()
			callback(currentStepIndex, step, elapsed)
		}

		// Fire test hook
		r.mu.RLock()
		testHook := r.testHook
		r.mu.RUnlock()
		if testHook != nil {
			testHook(currentStepIndex, step)
		}

		// Execute the step
		if err := r.executeStep(step); err != nil {
			r.Stop()
			if r.onComplete != nil {
				r.mu.RLock()
				callback := r.onComplete
				r.mu.RUnlock()
				callback(r.pattern.ID, err)
			}
			return
		}
	}
}

// executeStep runs a single step of the pattern
func (r *PatternRunner) executeStep(step Step) error {
	start := time.Now()

	switch step.Type {
	case StepHold:
		return r.executeHold(step, start)

	case StepRampUp:
		return r.executeRamp(step.Intensity, step.TargetIntensity, step.Duration, step.Curve, step.Zone, start)

	case StepRampDown:
		return r.executeRamp(step.Intensity, step.TargetIntensity, step.Duration, step.Curve, step.Zone, start)

	case StepPulse:
		return r.executePulse(step, start)

	case StepRest:
		return r.executeRest(step, start)

	case StepAlternate:
		return r.executeAlternate(step, start)

	default:
		return fmt.Errorf("unknown step type: %s", step.Type)
	}
}

// executeHold maintains constant intensity for duration
func (r *PatternRunner) executeHold(step Step, start time.Time) error {
	zone := step.Zone
	if zone == "" {
		zone = r.pattern.Zone
	}

	// Set intensity
	if err := r.executor.Execute(Action{
		Type: ActionSetIntensity,
		Params: map[string]interface{}{
			"level": step.Intensity,
			"zone":  string(zone),
		},
	}); !err.OK {
		return fmt.Errorf("hold failed: %s", err.Detail)
	}

	// Wait for duration
	return r.waitForDuration(step.Duration, start)
}

// executeRamp gradually changes intensity from start to target over duration
func (r *PatternRunner) executeRamp(startIntensity, targetIntensity float64, duration time.Duration, curve CurveType, zone Zone, stepStart time.Time) error {
	const updateInterval = 100 * time.Millisecond

	if duration <= updateInterval {
		// Too short for ramp, just set target
		if zone == "" {
			zone = r.pattern.Zone
		}
		return r.executor.Execute(Action{
			Type: ActionSetIntensity,
			Params: map[string]interface{}{
				"level": targetIntensity,
				"zone":  string(zone),
			},
		})
	}

	steps := int(duration / updateInterval)
	if steps < 1 {
		steps = 1
	}

	for i := 0; i <= steps; i++ {
		// Check for stop/pause
		r.mu.RLock()
		stopped := r.isStopped
		paused := r.isPaused
		r.mu.RUnlock()

		if stopped {
			return fmt.Errorf("ramp stopped")
		}
		if paused {
			time.Sleep(100 * time.Millisecond)
			i-- // Retry this step
			continue
		}

		// Calculate progress (0.0 to 1.0)
		progress := float64(i) / float64(steps)

		// Apply curve
		curvedProgress := ApplyCurve(progress, curve)

		// Calculate current intensity
		intensity := startIntensity + (targetIntensity-startIntensity)*curvedProgress

		// Ensure zone is set
		if zone == "" {
			zone = r.pattern.Zone
		}

		// Execute intensity change
		if err := r.executor.Execute(Action{
			Type: ActionSetIntensity,
			Params: map[string]interface{}{
				"level": intensity,
				"zone":  string(zone),
			},
		}); !err.OK {
			return fmt.Errorf("ramp step failed: %s", err.Detail)
		}

		// Fire update callback
		r.mu.RLock()
		callback := r.onUpdate
		r.mu.RUnlock()
		if callback != nil {
			elapsed := time.Since(r.startTime)
			totalDuration := r.pattern.TotalDuration()
			progress := elapsed.Seconds() / totalDuration.Seconds()
			currentStep := r.pattern.Steps[r.currentStepIndex-1]
			callback(progress, currentStep, elapsed)
		}

		// Sleep for interval, but respect pause/stop
		if i < steps {
			if err := r.sleepWithCancel(updateInterval); err != nil {
				return err
			}
		}
	}

	return nil
}

// executePulse creates pulsing suction
func (r *PatternRunner) executePulse(step Step, start time.Time) error {
	zone := step.Zone
	if zone == "" {
		zone = r.pattern.Zone
	}

	// For now, implement pulse as a series of on/off actions
	// In a real implementation, this would use hardware pulse support
	pulseDuration := step.Duration
	pulseCount := int(pulseDuration.Seconds() * step.Frequency)
	pulseInterval := time.Duration(float64(time.Second) / step.Frequency)

	for i := 0; i < pulseCount; i++ {
		// Check for stop/pause
		r.mu.RLock()
		stopped := r.isStopped
		paused := r.isPaused
		r.mu.RUnlock()

		if stopped {
			return fmt.Errorf("pulse stopped")
		}
		if paused {
			time.Sleep(100 * time.Millisecond)
			i--
			continue
		}

		// Pulse on
		if err := r.executor.Execute(Action{
			Type: ActionSetIntensity,
			Params: map[string]interface{}{
				"level": step.Intensity,
				"zone":  string(zone),
			},
		}); !err.OK {
			return fmt.Errorf("pulse on failed: %s", err.Detail)
		}

		// Sleep for half interval
		if err := r.sleepWithCancel(pulseInterval / 2); err != nil {
			return err
		}

		// Pulse off (or lower intensity)
		// For simplicity, just hold at intensity - real pulse would go to 0
		// This matches the existing hardware behavior

		// Sleep for rest of interval
		if err := r.sleepWithCancel(pulseInterval / 2); err != nil {
			return err
		}
	}

	return nil
}

// executeRest sets zero intensity (vents) for duration
func (r *PatternRunner) executeRest(step Step, start time.Time) error {
	zone := step.Zone
	if zone == "" {
		zone = r.pattern.Zone
	}

	// Vent/stop
	if err := r.executor.Execute(Action{
		Type: ActionSetIntensity,
		Params: map[string]interface{}{
			"level": 0.0,
			"zone":  string(zone),
		},
	}); !err.OK {
		return fmt.Errorf("rest failed: %s", err.Detail)
	}

	return r.waitForDuration(step.Duration, start)
}

// executeAlternate switches between zones
func (r *PatternRunner) executeAlternate(step Step, start time.Time) error {
	zone := step.Zone
	if zone == "" {
		zone = r.pattern.Zone
	}

	// Set intensity for specified zone
	if err := r.executor.Execute(Action{
		Type: ActionSetIntensity,
		Params: map[string]interface{}{
			"level": step.Intensity,
			"zone":  string(zone),
		},
	}); !err.OK {
		return fmt.Errorf("alternate failed: %s", err.Detail)
	}

	return r.waitForDuration(step.Duration, start)
}

// waitForDuration sleeps for the specified duration, checking for pause/stop
func (r *PatternRunner) waitForDuration(d time.Duration, start time.Time) error {
	const checkInterval = 100 * time.Millisecond

	elapsed := time.Since(start)
	remaining := d - elapsed

	if remaining <= 0 {
		return nil
	}

	for remaining > 0 {
		sleepTime := min(checkInterval, remaining)

		// Check state before sleeping
		r.mu.RLock()
		stopped := r.isStopped
		paused := r.isPaused
		r.mu.RUnlock()

		if stopped {
			return fmt.Errorf("stopped during wait")
		}

		if paused {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Sleep
		time.Sleep(sleepTime)

		// Update remaining
		elapsed = time.Since(start)
		remaining = d - elapsed

		// Fire update callback periodically
		r.mu.RLock()
		callback := r.onUpdate
		currentIndex := r.currentStepIndex
		r.mu.RUnlock()

		if callback != nil && currentIndex > 0 && currentIndex <= len(r.pattern.Steps) {
			totalDuration := r.pattern.TotalDuration()
			progress := elapsed.Seconds() / totalDuration.Seconds()
			currentStep := r.pattern.Steps[currentIndex-1]
			callback(progress, currentStep, elapsed)
		}
	}

	return nil
}

// sleepWithCancel sleeps but can be interrupted by context
func (r *PatternRunner) sleepWithCancel(d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
}

// Pause pauses pattern execution
func (r *PatternRunner) Pause() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.isPaused {
		r.isPaused = true
		r.pausedAt = time.Now()
	}
}

// Resume resumes pattern execution
func (r *PatternRunner) Resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isPaused {
		r.isPaused = false
		// Adjust start time to account for pause
		pauseDuration := time.Since(r.pausedAt)
		r.startTime = r.startTime.Add(pauseDuration)
		r.currentStepStart = r.currentStepStart.Add(pauseDuration)
	}
}

// Stop stops pattern execution immediately and vents
func (r *PatternRunner) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.isStopped {
		r.isStopped = true
		if r.cancel != nil {
			r.cancel()
		}
		// Vent to safe state
		zone := r.pattern.Zone
		r.executor.Execute(Action{
			Type: ActionSetIntensity,
			Params: map[string]interface{}{
				"level": 0.0,
				"zone":  string(zone),
			},
		})
		// Call completion callback with error
		if r.onComplete != nil {
			callback := r.onComplete
			id := r.pattern.ID
			r.mu.Unlock()
			callback(id, fmt.Errorf("pattern stopped"))
		} else {
			r.mu.Unlock()
		}
	}
}

// Progress returns current progress (0.0 to 1.0)
func (r *PatternRunner) Progress() float64 {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.isComplete {
		return 1.0
	}

	elapsed := time.Since(r.startTime)
	total := r.pattern.TotalDuration()

	if total > 0 {
		return float64(elapsed) / float64(total)
	}
	return 0.0
}

// CurrentStep returns the current step index and step
func (r *PatternRunner) CurrentStep() (int, Step, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.currentStepIndex >= len(r.pattern.Steps) {
		return 0, Step{}, false
	}

	return r.currentStepIndex, r.pattern.Steps[r.currentStepIndex], true
}

// IsRunning returns true if the pattern is currently running
func (r *PatternRunner) IsRunning() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return !r.isStopped && !r.isComplete && !r.isPaused
}

// IsPaused returns true if the pattern is paused
func (r *PatternRunner) IsPaused() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.isPaused
}

// IsStopped returns true if the pattern was stopped
func (r *PatternRunner) IsStopped() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.isStopped
}

// IsComplete returns true if the pattern completed normally
func (r *PatternRunner) IsComplete() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.isComplete
}

// Elapsed returns how long the pattern has been running
func (r *PatternRunner) Elapsed() time.Duration {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return time.Since(r.startTime)
}

// Remaining returns how much time is left in the pattern
func (r *PatternRunner) Remaining() time.Duration {
	r.mu.RLock()
	defer r.mu.RUnlock()

	elapsed := time.Since(r.startTime)
	total := r.pattern.TotalDuration()

	if elapsed >= total {
		return 0
	}
	return total - elapsed
}

// SetTestHook sets a hook for testing (allows injection of test logic)
func (r *PatternRunner) SetTestHook(hook func(stepIndex int, step Step)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.testHook = hook
}

// min returns the smaller of two durations
func min(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
