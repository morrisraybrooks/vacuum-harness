package adc

import "testing"

// THE OTHER TWO PRESSURE CHANNELS HAD NO NAMES.
//
// IsPressureChannel has always said channels 0-2 are pressure sensors, and
// cmd/estop watches all three by number ("outer seal, tank, clitoral
// cylinder"). Only channel 0 was ever named. The tank and the insert were
// bare integers at every call site, which is how a dual-zone regulator picks
// up the wrong one.
func TestEveryPressureChannelIsNamed(t *testing.T) {
	for _, c := range []struct {
		name string
		ch   int
	}{
		{"OuterSealChannel", OuterSealChannel},
		{"TankChannel", TankChannel},
		{"InnerChannel", InnerChannel},
	} {
		if !IsPressureChannel(c.ch) {
			t.Errorf("%s = %d is not a pressure channel", c.name, c.ch)
		}
	}
}

// THE THREE ARE DISTINCT. A copy-paste that pointed the insert at the shell
// would read a plausible pressure from the wrong chamber and regulate the
// wrong zone.
func TestThePressureChannelsAreDistinct(t *testing.T) {
	seen := map[int]string{}
	for name, ch := range map[string]int{
		"OuterSealChannel": OuterSealChannel,
		"TankChannel":      TankChannel,
		"InnerChannel":     InnerChannel,
	} {
		if prev, dup := seen[ch]; dup {
			t.Errorf("%s and %s are both channel %d", prev, name, ch)
		}
		seen[ch] = name
	}
}
