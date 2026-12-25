package safety

import (
	"testing"

	"github.com/morris/vacuum-agents/safety/limits"
)

// rateOver feeds a series and returns the rate the monitor computed.
func rateOver(t *testing.T, samples []float64) float64 {
	t.Helper()
	hw := newFakeAVL(samples[0])
	m := NewAntiDetachmentMonitor(hw)
	m.SetResponseDelay(0)
	m.SetResealTimings(1, 1)
	for _, p := range samples {
		hw.setPressure(p)
		m.ProcessReading(p)
	}
	return m.PressureRate()
}

// ramp builds n samples falling by step each sample.
func ramp(start, step float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = start - step*float64(i)
	}
	return out
}

// A clean fall must read the same as it always did: the estimator changed,
// the calibration did not. Ten samples at 100Hz is a 90ms window, so a fall
// of 0.5 mmHg per sample is 4.5 mmHg per 90ms, which is 5.0 per 100ms.
func TestACleanFallStillReadsTheSameRate(t *testing.T) {
	got := rateOver(t, ramp(70, 0.5, 10))
	if got < 4.9 || got > 5.1 {
		t.Errorf("a 0.5 mmHg/sample fall read %.3f mmHg/100ms, want about 5.0", got)
	}
}

// A flat line is no rate at all.
func TestAFlatSignalHasNoRate(t *testing.T) {
	flat := make([]float64, 20)
	for i := range flat {
		flat[i] = 65
	}
	if got := rateOver(t, flat); got < -0.001 || got > 0.001 {
		t.Errorf("a flat signal read %.4f mmHg/100ms", got)
	}
}

// ONE BAD SAMPLE MUST NOT BE THE ANSWER.
//
// The rate used to be (oldest - newest) / window: a two-point difference, so
// a single noisy reading at either end WAS the rate, with nothing to damp it.
// A least-squares slope over the whole window spreads one bad sample across
// ten, which is the difference between a glitch and a reseal sequence.
func TestASingleSpikeDoesNotBecomeTheRate(t *testing.T) {
	clean := make([]float64, 10)
	for i := range clean {
		clean[i] = 65
	}

	// A 6 mmHg dropout on the newest sample only.
	spiked := append([]float64{}, clean...)
	spiked[len(spiked)-1] = 59

	twoPoint := (spiked[0] - spiked[len(spiked)-1]) / 0.9 // the old formula
	got := rateOver(t, spiked)

	t.Logf("one 6 mmHg spike: two-point would read %.2f, the fit reads %.2f (threshold %.1f)",
		twoPoint, got, limits.RapidLeakRateThreshold)

	if twoPoint <= limits.RapidLeakRateThreshold {
		t.Fatalf("test premise wrong: the old formula read %.2f, which does not trip", twoPoint)
	}
	if got > limits.RapidLeakRateThreshold {
		t.Errorf("a single spike still trips the rapid-leak threshold: %.2f", got)
	}
	if got >= twoPoint {
		t.Errorf("the fit (%.2f) is no better than the two-point difference (%.2f)", got, twoPoint)
	}
}

// A spike at the OLDEST end was just as dangerous, and must be damped too.
func TestASpikeAtTheOldestSampleIsAlsoDamped(t *testing.T) {
	spiked := make([]float64, 10)
	for i := range spiked {
		spiked[i] = 65
	}
	spiked[0] = 71 // a high outlier at the far end reads as a fall

	twoPoint := (spiked[0] - spiked[len(spiked)-1]) / 0.9
	got := rateOver(t, spiked)
	t.Logf("spike at the oldest sample: two-point %.2f, fit %.2f", twoPoint, got)

	if got > limits.RapidLeakRateThreshold {
		t.Errorf("a spike at the oldest sample still trips: %.2f", got)
	}
}

// A REAL rapid leak must still be caught. Robustness that misses the thing it
// is watching for is worse than the noise.
func TestARealRapidLeakIsStillCaught(t *testing.T) {
	// Falling 1.5 mmHg per sample: 13.5 mmHg across the 90ms window.
	got := rateOver(t, ramp(70, 1.5, 10))
	if got <= limits.RapidLeakRateThreshold {
		t.Errorf("a genuine fast leak read %.2f mmHg/100ms, under the %.1f threshold",
			got, limits.RapidLeakRateThreshold)
	}
}

// A cup actually coming off is a cliff, not a ramp, and must trip within the
// window rather than waiting for it to fill.
func TestACliffTripsTheDetector(t *testing.T) {
	s := []float64{65, 65, 65, 65, 65, 40, 30, 22, 16, 12}
	got := rateOver(t, s)
	if got <= limits.RapidLeakRateThreshold {
		t.Errorf("a cup coming off read %.2f mmHg/100ms, under the %.1f threshold",
			got, limits.RapidLeakRateThreshold)
	}
}
