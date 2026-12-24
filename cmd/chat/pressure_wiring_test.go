package main

import (
	"errors"
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

// A live session must not start blind. A sensor whose every pressure channel
// is railed or erroring is the case this whole subsystem exists to end.
func TestSensorCheckRefusesWhenEveryChannelIsFaulted(t *testing.T) {
	r := adc.NewFakeReader()
	for ch := 0; ch <= 2; ch++ {
		r.SetRaw(ch, adc.RailRaw)
	}
	if err := checkSensor(r); err == nil {
		t.Fatal("checkSensor = nil with every pressure channel railed; a live session would start blind")
	}
}

func TestSensorCheckRefusesWhenEveryChannelErrors(t *testing.T) {
	r := adc.NewFakeReader()
	for ch := 0; ch <= 2; ch++ {
		r.SetError(ch, errors.New("spi transfer"))
	}
	if err := checkSensor(r); err == nil {
		t.Fatal("checkSensor = nil with every channel erroring")
	}
}

func TestSensorCheckPassesWhenTheSensorReads(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetPressure(0, 12)
	r.SetPressure(1, 10)
	r.SetPressure(2, 11)
	if err := checkSensor(r); err != nil {
		t.Fatalf("checkSensor = %v, want nil", err)
	}
}

// One dead channel among three is not a reason to refuse: supervision still
// has two sensors, and the spec says a fault is total or it is nothing.
func TestSensorCheckPassesWithOneDeadChannel(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, adc.RailRaw)
	r.SetPressure(1, 10)
	r.SetPressure(2, 11)
	if err := checkSensor(r); err != nil {
		t.Fatalf("checkSensor = %v, want nil with two channels reading", err)
	}
}

func TestDryRunNeedsNoSensor(t *testing.T) {
	t.Setenv("HARDWARE_LIVE", "")
	_, mode, cleanup := selectExecutor()
	defer cleanup()
	if mode != "DRY-RUN hardware" {
		t.Fatalf("mode = %q, want DRY-RUN hardware", mode)
	}
}
