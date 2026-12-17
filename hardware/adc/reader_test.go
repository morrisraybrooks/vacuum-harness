package adc_test

import (
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/morris/vacuum-agents/hardware/adc"
)

func TestFakeReaderReadPressureUsesConversion(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, 512)

	got, err := r.ReadPressure(0)
	if err != nil {
		t.Fatalf("ReadPressure: %v", err)
	}
	want := adc.PressureFromRaw(0, 512, adc.DefaultSlopeMmHgPerVolt, adc.DefaultOffsetMmHg)
	if math.Abs(got-want) > eps {
		t.Errorf("ReadPressure(0) = %v, want %v", got, want)
	}
}

func TestFakeReaderReadRawReturnsWhatWasSet(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(2, 777)
	got, err := r.ReadRaw(2)
	if err != nil {
		t.Fatalf("ReadRaw: %v", err)
	}
	if got != 777 {
		t.Errorf("ReadRaw(2) = %d, want 777", got)
	}
}

// TestFakeReaderErrorPropagates covers Review Focus 1: a read error must reach
// the caller. A monitor that treats an error as "pressure fine" is the failure
// this guards against.
func TestFakeReaderErrorPropagates(t *testing.T) {
	r := adc.NewFakeReader()
	boom := errors.New("spi transfer failed")
	r.SetError(0, boom)

	if _, err := r.ReadPressure(0); !errors.Is(err, boom) {
		t.Errorf("ReadPressure error = %v, want %v", err, boom)
	}
	if _, err := r.ReadRaw(0); !errors.Is(err, boom) {
		t.Errorf("ReadRaw error = %v, want %v", err, boom)
	}

	r.SetError(0, nil)
	if _, err := r.ReadPressure(0); err != nil {
		t.Errorf("ReadPressure after clearing error = %v, want nil", err)
	}
}

func TestReadPressureRejectsInvalidChannel(t *testing.T) {
	r := adc.NewFakeReader()
	for _, ch := range []int{-1, 8, 99} {
		if _, err := r.ReadPressure(ch); err == nil {
			t.Errorf("ReadPressure(%d) = nil error, want an error", ch)
		}
		if _, err := r.ReadRaw(ch); err == nil {
			t.Errorf("ReadRaw(%d) = nil error, want an error", ch)
		}
	}
}

func TestFakeReaderRailPinnedSurfacesAsNegative(t *testing.T) {
	r := adc.NewFakeReader()
	r.SetRaw(0, 1023)
	got, err := r.ReadPressure(0)
	if err != nil {
		t.Fatalf("ReadPressure: %v", err)
	}
	if got != -1.0 {
		t.Errorf("ReadPressure(0) with rail-pinned raw = %v, want -1.0", got)
	}
}

// TestFakeReaderConcurrentUse exists because the pressure monitor polls at
// 200 Hz while the reset handler reads the same Reader (ledger Ruling P2).
func TestFakeReaderConcurrentUse(t *testing.T) {
	r := adc.NewFakeReader()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = r.ReadPressure(0) }()
		go func() { defer wg.Done(); r.SetRaw(0, 500) }()
	}
	wg.Wait()
}

func TestFakeReaderCloseIsSafe(t *testing.T) {
	r := adc.NewFakeReader()
	if err := r.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
	if _, err := r.ReadPressure(0); err == nil {
		t.Error("ReadPressure after Close = nil error, want an error")
	}
}
