// Package physio reads the person out of the machine's own sensors.
//
// The outer chamber is a sealed air volume around vascular tissue, so every
// heartbeat changes the tissue volume slightly and modulates the chamber
// pressure with it. That is the same measurement an air plethysmograph makes,
// and it means the AVL pressure line already carries a pulse - no new hardware,
// just the signal that is in there underneath the vacuum level.
//
// # WHAT THIS IS UP AGAINST
//
// The pulse is a ripple of well under a mmHg riding on a vacuum level of tens
// of mmHg that drifts on its own as tissue engorges. One ADC count on the
// shipped MCP3008 front end is about 0.08 mmHg, so a 0.5 mmHg pulse is about
// six counts. The pump, when it runs, is a pressure source that buries the lot.
//
// So this measures TIMING, never amplitude. Peak-to-peak intervals survive
// noise that would wreck any attempt to measure how big the pulse was, and the
// median of those intervals throws out the artifacts that survive anyway.
//
// It would rather say nothing than guess: every path that cannot find a
// consistent rhythm reports not-ok instead of a number.
package physio

import (
	"math"
	"sort"
	"sync"
)

const (
	// The band of believable human heart rates. Below and above this, a
	// rhythm in the signal is something other than a pulse.
	minBPM = 42.0
	maxBPM = 210.0

	// detrendSeconds is the moving-average window subtracted from the signal
	// to remove the vacuum level and its drift. Longer than a beat at the
	// slowest rate, so the average follows the baseline and not the pulse.
	detrendSeconds = 2.0
	// smoothSeconds is a short average over the detrended signal, to stop
	// single-count ADC jitter registering as a peak.
	smoothSeconds = 0.05

	// windowSeconds is how much history is kept. Long enough for several
	// beats at the slowest rate.
	windowSeconds = 12.0
	// minSeconds is the least data that may produce a reading.
	minSeconds = 4.0

	// minBeats is the fewest intervals that can establish a rhythm.
	minBeats = 4
	// intervalTolerance is how far an interval may sit from the median and
	// still count as part of the same rhythm.
	intervalTolerance = 0.25
	// minConfidence is the least agreement among intervals that may be
	// reported as a reading at all.
	minConfidence = 0.5

	// minAutocorrelation is how periodic the signal must actually be at the
	// detected rate. Interval agreement alone is not enough: the refractory
	// gap in findPeaks imposes a minimum spacing, which makes even random
	// peaks look evenly spread. Measured on pure sensor noise, interval
	// agreement reached 0.57 and reported a confident 122 bpm. Autocorrelation
	// asks the different question - does the waveform actually repeat at this
	// period - and noise does not.
	minAutocorrelation = 0.35

	// defaultMaxPulseAmplitude is the largest peak-to-peak swing, in mmHg,
	// that is still credible as a heartbeat in a sealed chamber.
	//
	// This is the orgasm guard. Contractions near 0.8Hz are 48 bpm, a
	// believable slow heart rate, and they are genuinely periodic - so no
	// amount of rhythm analysis separates them from a pulse. What separates
	// them is SIZE: a pulse is a fraction of a mmHg to a couple of mmHg,
	// while contractions move the chamber by many. Over this, the detector
	// says it cannot tell rather than reporting the contraction rate as a
	// heart rate.
	//
	// NEEDS BENCH CALIBRATION. The real figure depends on chamber volume and
	// compliance, and until someone logs raw counts from the actual cup this
	// is an estimate.
	defaultMaxPulseAmplitude = 3.0
)

// PulseDetector turns a stream of chamber pressure samples into a heart rate.
type PulseDetector struct {
	mu sync.Mutex

	sampleHz float64
	samples  []float64
	maxLen   int

	pumpRunning bool
	// poisoned marks the history as containing pump pressure rather than
	// physiology. Cleared only by collecting a fresh window.
	poisoned bool

	maxAmplitude float64
}

// NewPulseDetector builds a detector for a given sample rate.
func NewPulseDetector(sampleHz float64) *PulseDetector {
	if sampleHz <= 0 {
		sampleHz = 100
	}
	return &PulseDetector{
		sampleHz:     sampleHz,
		maxLen:       int(windowSeconds * sampleHz),
		samples:      make([]float64, 0, int(windowSeconds*sampleHz)),
		maxAmplitude: defaultMaxPulseAmplitude,
	}
}

// SetMaxPulseAmplitude sets the largest swing still credible as a heartbeat,
// in mmHg peak to peak. Above it the detector reports nothing, on the grounds
// that the chamber is being moved by something bigger than a heart. Set this
// from a bench measurement of the real cup.
func (d *PulseDetector) SetMaxPulseAmplitude(mmHg float64) {
	d.mu.Lock()
	d.maxAmplitude = mmHg
	d.mu.Unlock()
}

// Add feeds one chamber pressure sample, in mmHg.
func (d *PulseDetector) Add(mmHg float64) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.pumpRunning {
		// Pump pressure is not physiology. Keep the history empty rather than
		// filling it with something that would later look like a rhythm.
		d.samples = d.samples[:0]
		d.poisoned = true
		return
	}
	if d.poisoned {
		// The pump has stopped but the chamber is still settling, and the
		// samples that arrived during it are gone. Start clean.
		d.poisoned = false
		d.samples = d.samples[:0]
	}

	d.samples = append(d.samples, mmHg)
	if len(d.samples) > d.maxLen {
		d.samples = d.samples[len(d.samples)-d.maxLen:]
	}
}

// SetPumpRunning gates the detector. While the pump runs nothing is collected
// and nothing is reported.
func (d *PulseDetector) SetPumpRunning(on bool) {
	d.mu.Lock()
	d.pumpRunning = on
	if on {
		d.samples = d.samples[:0]
		d.poisoned = true
	}
	d.mu.Unlock()
}

// Reset forgets everything.
func (d *PulseDetector) Reset() {
	d.mu.Lock()
	d.samples = d.samples[:0]
	d.poisoned = false
	d.mu.Unlock()
}

// BPM returns the heart rate, a confidence from 0 to 1, and whether there is
// a reading at all.
//
// ok is false whenever the detector cannot find a consistent rhythm: too
// little data, no peaks, intervals that disagree, or the pump running. A
// caller that gets ok=false has no heart rate, which is a different thing
// from a heart rate of zero.
func (d *PulseDetector) BPM() (float64, float64, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.pumpRunning || len(d.samples) < int(minSeconds*d.sampleHz) {
		return 0, 0, false
	}

	filtered := bandpass(d.samples, d.sampleHz)

	// Too big to be a heart. Contractions are periodic and sit squarely in
	// the pulse band, so rhythm cannot rule them out - only size can.
	if swing := peakToPeak(filtered); d.maxAmplitude > 0 && swing > d.maxAmplitude {
		return 0, 0, false
	}

	peaks := findPeaks(filtered, d.sampleHz)
	if len(peaks) < minBeats+1 {
		return 0, 0, false
	}

	intervals := make([]float64, 0, len(peaks)-1)
	for i := 1; i < len(peaks); i++ {
		intervals = append(intervals, float64(peaks[i]-peaks[i-1])/d.sampleHz)
	}

	med := median(intervals)
	if med <= 0 {
		return 0, 0, false
	}

	// Confidence is how much of the rhythm agrees with itself. Scattered
	// intervals mean peaks that are not beats.
	agree := 0
	for _, iv := range intervals {
		if math.Abs(iv-med)/med <= intervalTolerance {
			agree++
		}
	}
	confidence := float64(agree) / float64(len(intervals))

	bpm := 60.0 / med
	if bpm < minBPM || bpm > maxBPM {
		return 0, confidence, false
	}
	if confidence < minConfidence {
		return 0, confidence, false
	}

	// Does the waveform actually repeat at this period? Evenly spaced peaks
	// are not the same thing as a rhythm.
	ac := autocorrelation(filtered, int(math.Round(med*d.sampleHz)))
	if ac < minAutocorrelation {
		return 0, confidence * ac, false
	}

	// Recompute from the agreeing intervals only, so one missed beat does not
	// drag the rate.
	good := make([]float64, 0, len(intervals))
	for _, iv := range intervals {
		if math.Abs(iv-med)/med <= intervalTolerance {
			good = append(good, iv)
		}
	}
	return 60.0 / median(good), confidence, true
}

// bandpass removes the vacuum level and its drift with a long moving average,
// then takes a short average to damp single-count jitter. What is left is the
// part of the signal that changes at pulse rate.
func bandpass(xs []float64, sampleHz float64) []float64 {
	long := int(detrendSeconds * sampleHz)
	if long < 3 {
		long = 3
	}
	detrended := subtractMovingAverage(xs, long)

	short := int(smoothSeconds * sampleHz)
	if short < 2 {
		return detrended
	}
	return movingAverage(detrended, short)
}

// movingAverage is a centred average of width w.
func movingAverage(xs []float64, w int) []float64 {
	out := make([]float64, len(xs))
	half := w / 2
	for i := range xs {
		lo := i - half
		if lo < 0 {
			lo = 0
		}
		hi := i + half
		if hi >= len(xs) {
			hi = len(xs) - 1
		}
		sum := 0.0
		for j := lo; j <= hi; j++ {
			sum += xs[j]
		}
		out[i] = sum / float64(hi-lo+1)
	}
	return out
}

func subtractMovingAverage(xs []float64, w int) []float64 {
	avg := movingAverage(xs, w)
	out := make([]float64, len(xs))
	for i := range xs {
		out[i] = xs[i] - avg[i]
	}
	return out
}

// findPeaks returns the indices of upward peaks that are large enough and far
// enough apart to be beats.
//
// The height bar is a fraction of the signal's own spread rather than a fixed
// pressure, because the pulse amplitude depends on the chamber and the person,
// and the refractory gap is the shortest believable beat interval - without it
// the dicrotic notch on each pulse would be counted as a second beat.
func findPeaks(xs []float64, sampleHz float64) []int {
	if len(xs) < 3 {
		return nil
	}

	spread := stddev(xs)
	if spread <= 0 {
		return nil
	}
	threshold := spread * 0.5
	refractory := int(60.0 / maxBPM * sampleHz)
	if refractory < 1 {
		refractory = 1
	}

	var peaks []int
	for i := 1; i < len(xs)-1; i++ {
		if xs[i] <= threshold {
			continue
		}
		if xs[i] < xs[i-1] || xs[i] < xs[i+1] {
			continue
		}
		if n := len(peaks); n > 0 && i-peaks[n-1] < refractory {
			// Too soon to be another beat: keep whichever is taller.
			if xs[i] > xs[peaks[n-1]] {
				peaks[n-1] = i
			}
			continue
		}
		peaks = append(peaks, i)
	}
	return peaks
}

// peakToPeak is the full swing of the filtered signal, ignoring the extreme
// tails so one outlying sample does not set it.
func peakToPeak(xs []float64) float64 {
	if len(xs) < 20 {
		return 0
	}
	s := append([]float64{}, xs...)
	sort.Float64s(s)
	lo := s[len(s)/50]
	hi := s[len(s)-1-len(s)/50]
	return hi - lo
}

// autocorrelation is the normalised correlation of the signal with itself one
// period later, from -1 to 1. A real pulse repeats and scores high; noise with
// evenly spaced peaks does not.
func autocorrelation(xs []float64, lag int) float64 {
	if lag < 1 || lag >= len(xs) {
		return 0
	}
	mean := 0.0
	for _, v := range xs {
		mean += v
	}
	mean /= float64(len(xs))

	var num, den float64
	for i := 0; i < len(xs)-lag; i++ {
		num += (xs[i] - mean) * (xs[i+lag] - mean)
	}
	for _, v := range xs {
		d := v - mean
		den += d * d
	}
	if den == 0 {
		return 0
	}
	return num / den * float64(len(xs)) / float64(len(xs)-lag)
}

func stddev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range xs {
		mean += v
	}
	mean /= float64(len(xs))

	sum := 0.0
	for _, v := range xs {
		d := v - mean
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(xs)-1))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64{}, xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
