package fluid

import (
	"testing"
	"time"
)

func warmReading(tempDelta, weightDelta float64) SensorReading {
	return SensorReading{
		Timestamp:        time.Now(),
		TemperatureDelta: tempDelta,
		WeightDelta:      weightDelta,
		IsValid:          true,
	}
}

// THE CODE CONTRADICTED ITS OWN COMMENT.
//
//	// Check temperature
//	if reading.TemperatureDelta >= a.config.TemperatureThresholdC {
//		// Temperature alone doesn't indicate fluid, but combined with others it helps
//		// For now, just flag as potential detection
//		return a.createFluidDetection(reading, MethodTemperature, 0)
//	}
//
// It says temperature alone does not indicate fluid, and then returns a
// fluid detection from temperature alone. Body heat, a warm room, or a hand
// resting on the cup all clear a 0.5 C delta. Since today those detections
// carry real consequences, so a false positive is not just a wrong number.
func TestTemperatureAloneIsNotFluid(t *testing.T) {
	a := newTestAnalyst(t)

	got := a.DetectFluid([]SensorReading{warmReading(5.0, 0)})

	if len(got) != 0 {
		t.Errorf("a 5 C warm-up with no weight change produced %d detection(s): %+v",
			len(got), got)
	}
}

// IT STILL CORROBORATES, which is what the comment always said it was for:
// a weight change too small to clear the volume threshold on its own, plus
// warmth, is more than either alone.
func TestTemperatureCorroboratesAWeightChange(t *testing.T) {
	a := newTestAnalyst(t)

	// Weight over its own threshold, warmth over its own threshold.
	got := a.DetectFluid([]SensorReading{warmReading(5.0, 0.6)})

	if len(got) == 0 {
		t.Fatal("warmth alongside a real weight change produced no detection")
	}
}

// Cold and still is nothing at all.
func TestNeitherWarmNorHeavyIsNotFluid(t *testing.T) {
	a := newTestAnalyst(t)

	got := a.DetectFluid([]SensorReading{warmReading(0.01, 0.01)})

	if len(got) != 0 {
		t.Errorf("a still, cold reading produced %d detection(s)", len(got))
	}
}

// And a weight change big enough on its own is still a detection without any
// warmth at all — this must not have become a requirement.
func TestWeightAloneIsStillFluid(t *testing.T) {
	a := newTestAnalyst(t)

	got := a.DetectFluid([]SensorReading{warmReading(0, 5.0)})

	if len(got) == 0 {
		t.Fatal("a 5 g weight change with no warmth produced no detection")
	}
}
