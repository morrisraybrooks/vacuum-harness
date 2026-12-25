package safety_test

import (
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
	"github.com/morris/vacuum-agents/safety"
)

// THE COMMENT SAID "No sensor sets this either", AND IT MEANT IT.
//
// AntiDetachmentMonitor.SetSwellingIndicator has existed since the port with
// nothing to call it. It matters because on the shell sensor alone, a person
// SWELLING and a cup SLIPPING OFF are the same reading: the AVL falling. The
// insert's own sensor is what separates them — if inner pressure is rising,
// the AVL drop has a physiological explanation and the monitor should not
// treat it as a seal failure.
//
// Channel 2 is that sensor. This watcher is the thing that finally reads it.
func TestSwellingIsSeenWhenInnerPressureRises(t *testing.T) {
	r := adc.NewFakeReader()
	w := safety.NewSwellingWatcher(r)

	r.SetPressure(adc.InnerChannel, 20.0)
	w.Sample()
	r.SetPressure(adc.InnerChannel, 30.0)
	w.Sample()

	if !w.Rising() {
		t.Error("inner pressure went 20 -> 30 and the watcher did not call it rising")
	}
}

// A FALLING OR STEADY INSERT IS NOT SWELLING. If this reported rising while
// the insert was doing nothing, it would excuse a genuine seal failure and
// the monitor would sit on its hands while the cup came off.
func TestSteadyOrFallingIsNotSwelling(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to float64
	}{
		{"steady", 30.0, 30.0},
		{"falling", 30.0, 20.0},
		{"noise up", 30.0, 30.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := adc.NewFakeReader()
			w := safety.NewSwellingWatcher(r)
			r.SetPressure(adc.InnerChannel, tc.from)
			w.Sample()
			r.SetPressure(adc.InnerChannel, tc.to)
			w.Sample()
			if w.Rising() {
				t.Errorf("%s (%.1f -> %.1f) was reported as swelling", tc.name, tc.from, tc.to)
			}
		})
	}
}

// A SENSOR THAT CANNOT BE READ IS NOT SWELLING.
//
// Erring toward "not swelling" is the safe direction: it leaves the monitor
// free to treat an AVL drop as a seal failure, which is the response that
// keeps the cup on. A read error must never manufacture an excuse.
func TestAFailedReadIsNotSwelling(t *testing.T) {
	r := adc.NewFakeReader()
	w := safety.NewSwellingWatcher(r)

	// Get it genuinely rising FIRST. Testing a failed read from a cold start
	// proves nothing: rising is already false there, so a watcher that simply
	// ignored errors would pass.
	r.SetPressure(adc.InnerChannel, 20.0)
	w.Sample()
	r.SetPressure(adc.InnerChannel, 40.0)
	w.Sample()
	if !w.Rising() {
		t.Fatal("setup failed: 20 -> 40 should read as rising")
	}

	r.SetError(adc.InnerChannel, errTest{})
	w.Sample()

	if w.Rising() {
		t.Error("the sensor failed and the watcher kept reporting swelling — " +
			"a dead sensor must not excuse an AVL drop")
	}
}

type errTest struct{}

func (errTest) Error() string { return "sensor unavailable" }
