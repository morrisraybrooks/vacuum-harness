package physio

import (
	"math"
	"math/rand"
	"testing"
)

const sampleHz = 100.0

// adcStep is one count of the shipped MCP3008 front end, mid-range: the
// smallest pressure change the machine can actually see.
const adcStep = 0.0806

// quantize rounds to the ADC's real resolution, so the tests measure what the
// hardware can report rather than what a float can hold.
func quantize(v float64) float64 { return math.Round(v/adcStep) * adcStep }

// pulseWave is a plausible arterial pressure pulse rather than a sine: a fast
// upstroke, a slower decay and a dicrotic notch. Shape matters, because peak
// timing is what the detector measures.
func pulseWave(phase float64) float64 {
	p := phase - math.Floor(phase)
	switch {
	case p < 0.15: // systolic upstroke
		return math.Sin(p / 0.15 * math.Pi / 2)
	case p < 0.45: // decay
		return math.Cos((p - 0.15) / 0.30 * math.Pi / 2 * 0.8)
	case p < 0.55: // dicrotic notch
		return 0.30 + 0.12*math.Sin((p-0.45)/0.10*math.Pi)
	default: // diastolic runoff
		return 0.30 * (1 - (p-0.55)/0.45)
	}
}

// feedPulse plays bpm beats a minute of amplitude amp onto baseline for the
// given seconds, with optional drift and noise, through the ADC quantizer.
func feedPulse(d *PulseDetector, bpm, amp, baseline, seconds, driftPerSec, noise float64) {
	n := int(seconds * sampleHz)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < n; i++ {
		t := float64(i) / sampleHz
		v := baseline + driftPerSec*t + amp*pulseWave(t*bpm/60.0)
		if noise > 0 {
			v += rng.NormFloat64() * noise
		}
		d.Add(quantize(v))
	}
}

func TestACleanPulseIsMeasured(t *testing.T) {
	for _, bpm := range []float64{48, 72, 110, 160} {
		d := NewPulseDetector(sampleHz)
		feedPulse(d, bpm, 1.0, 55, 12, 0, 0)

		got, conf, ok := d.BPM()
		if !ok {
			t.Errorf("%.0f bpm: no reading at all (confidence %.2f)", bpm, conf)
			continue
		}
		if math.Abs(got-bpm) > 3 {
			t.Errorf("%.0f bpm read as %.1f (confidence %.2f)", bpm, got, conf)
		}
		t.Logf("%.0f bpm -> %.1f bpm, confidence %.2f", bpm, got, conf)
	}
}

// The pulse is a small ripple on a large vacuum level that DRIFTS: engorgement
// lowers it over tens of seconds, and a slow leak would too. The detector must
// read the ripple, not the trend.
func TestAPulseIsFoundOnADriftingBaseline(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	// 0.6 mmHg pulse on 60 mmHg falling 0.8 mmHg per second: over 12 seconds
	// the baseline moves nearly 10 mmHg, sixteen times the pulse.
	feedPulse(d, 72, 0.6, 60, 12, -0.8, 0)

	got, conf, ok := d.BPM()
	if !ok {
		t.Fatalf("no reading on a drifting baseline (confidence %.2f)", conf)
	}
	if math.Abs(got-72) > 4 {
		t.Errorf("72 bpm on a drifting baseline read as %.1f", got)
	}
	t.Logf("drifting baseline: %.1f bpm, confidence %.2f", got, conf)
}

// At the resolution limit. A 0.5 mmHg pulse is about six ADC counts.
func TestASmallPulseAtTheResolutionLimit(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	feedPulse(d, 72, 0.5, 55, 12, 0, 0)

	got, conf, ok := d.BPM()
	t.Logf("0.5 mmHg pulse (about %.0f counts): ok=%v %.1f bpm, confidence %.2f",
		0.5/adcStep, ok, got, conf)
	if !ok {
		t.Error("a 0.5 mmHg pulse was not detected; that is within the sensor's resolution")
	} else if math.Abs(got-72) > 5 {
		t.Errorf("0.5 mmHg pulse read as %.1f bpm", got)
	}
}

// NO SIGNAL MUST MEAN NO READING. A detector that invents a heart rate from
// noise is worse than one that says it cannot tell.
func TestNoiseAloneProducesNoReading(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < int(12*sampleHz); i++ {
		d.Add(quantize(55 + rng.NormFloat64()*0.3))
	}
	if got, conf, ok := d.BPM(); ok {
		t.Errorf("pure noise produced a reading of %.1f bpm at confidence %.2f", got, conf)
	}
}

func TestAFlatSignalProducesNoReading(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	for i := 0; i < int(12*sampleHz); i++ {
		d.Add(55.0)
	}
	if got, _, ok := d.BPM(); ok {
		t.Errorf("a flat signal produced a reading of %.1f bpm", got)
	}
}

func TestTooLittleDataProducesNoReading(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	feedPulse(d, 72, 1.0, 55, 1.0, 0, 0) // one second
	if got, _, ok := d.BPM(); ok {
		t.Errorf("one second of data produced a reading of %.1f bpm", got)
	}
}

// THE PUMP IS A PRESSURE SOURCE. While it runs the AVL signal is the pump,
// not the person, and no heart rate may be reported from it.
func TestNothingIsReportedWhileThePumpRuns(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	feedPulse(d, 72, 1.0, 55, 12, 0, 0)
	if _, _, ok := d.BPM(); !ok {
		t.Fatal("precondition: a clean pulse should read")
	}

	d.SetPumpRunning(true)
	if got, _, ok := d.BPM(); ok {
		t.Errorf("a heart rate of %.1f was reported while the pump was running", got)
	}

	// And the pump's own pressure must not poison the estimate afterwards.
	for i := 0; i < int(3*sampleHz); i++ {
		d.Add(quantize(55 + 12*float64(i)/(3*sampleHz))) // pump ramping the chamber
	}
	d.SetPumpRunning(false)
	if got, _, ok := d.BPM(); ok {
		t.Errorf("a reading of %.1f bpm survived the pump running", got)
	}
}

// ORGASMIC CONTRACTIONS SIT INSIDE THE PULSE BAND.
//
// Spasms near 0.8Hz are 48 bpm, which is a believable slow heart rate, and
// they are far larger than a pulse. Frequency alone cannot separate them. The
// detector must not report that as a confident heart rate.
func TestSpasmsAreNotReportedAsAConfidentHeartRate(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	n := int(12 * sampleHz)
	for i := 0; i < n; i++ {
		t0 := float64(i) / sampleHz
		// A 72 bpm pulse of 0.8 mmHg buried under 8 mmHg of contraction.
		v := 55 + 0.8*pulseWave(t0*72.0/60.0) + 4.0*math.Sin(2*math.Pi*0.8*t0)
		d.Add(quantize(v))
	}
	got, conf, ok := d.BPM()
	t.Logf("during spasms: ok=%v %.1f bpm, confidence %.2f", ok, got, conf)
	if ok && conf > 0.5 && math.Abs(got-48) < 5 {
		t.Errorf("contractions were reported as a %.1f bpm heart rate at confidence %.2f", got, conf)
	}
}

// Reset clears the history, so a new session does not inherit the last one.
func TestResetClearsTheReading(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	feedPulse(d, 72, 1.0, 55, 12, 0, 0)
	if _, _, ok := d.BPM(); !ok {
		t.Fatal("precondition: should have a reading")
	}
	d.Reset()
	if got, _, ok := d.BPM(); ok {
		t.Errorf("after Reset the detector still reported %.1f bpm", got)
	}
}

// With realistic sensor noise on top. A standard deviation of 0.1 mmHg is
// about one and a quarter ADC counts.
func TestAPulseSurvivesSensorNoise(t *testing.T) {
	for _, noise := range []float64{0.05, 0.1, 0.2} {
		d := NewPulseDetector(sampleHz)
		feedPulse(d, 72, 0.8, 55, 12, -0.3, noise)
		got, conf, ok := d.BPM()
		t.Logf("noise sd %.2f mmHg (%.1f counts): ok=%v %.1f bpm, confidence %.2f",
			noise, noise/adcStep, ok, got, conf)
		if !ok {
			t.Errorf("a 0.8 mmHg pulse was lost under %.2f mmHg of noise", noise)
		} else if math.Abs(got-72) > 6 {
			t.Errorf("under %.2f mmHg noise the rate read %.1f bpm", noise, got)
		}
	}
}

// A rate that climbs must be followed, not averaged into the middle.
func TestARisingHeartRateIsFollowed(t *testing.T) {
	d := NewPulseDetector(sampleHz)

	// Settle at 70, then read; climb to 120, then read again.
	feedPulse(d, 70, 1.0, 55, 12, 0, 0.05)
	first, _, ok := d.BPM()
	if !ok {
		t.Fatal("no reading at the resting rate")
	}
	feedPulse(d, 120, 1.0, 55, 12, 0, 0.05)
	second, _, ok := d.BPM()
	if !ok {
		t.Fatal("no reading after the rate climbed")
	}
	t.Logf("rate climbed: %.1f bpm -> %.1f bpm", first, second)
	if second-first < 30 {
		t.Errorf("a climb from 70 to 120 bpm read as %.1f to %.1f", first, second)
	}
}

// The amplitude ceiling must reject contractions without rejecting a large
// but still credible pulse.
func TestALargePulseUnderTheCeilingStillReads(t *testing.T) {
	d := NewPulseDetector(sampleHz)
	d.SetMaxPulseAmplitude(3.0)
	feedPulse(d, 72, 1.2, 55, 12, 0, 0.05) // about 1.2 mmHg peak-to-peak

	got, conf, ok := d.BPM()
	t.Logf("1.2 mmHg pulse under a 3.0 ceiling: ok=%v %.1f bpm, confidence %.2f", ok, got, conf)
	if !ok {
		t.Error("a credible 1.2 mmHg pulse was rejected by the amplitude ceiling")
	}
}
