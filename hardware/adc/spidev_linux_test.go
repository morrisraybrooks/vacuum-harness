//go:build linux

package adc

import (
	"testing"
	"unsafe"
)

// TestSPIIOCTransferLayout pins the struct the kernel reads. If this drifts,
// every SPI transfer returns garbage, and garbage pressure readings reach the
// emergency stop. The kernel's struct spi_ioc_transfer is 32 bytes on both
// amd64 and arm64.
func TestSPIIOCTransferLayout(t *testing.T) {
	var m spiIOCTransfer
	if got := unsafe.Sizeof(m); got != 32 {
		t.Errorf("sizeof(spiIOCTransfer) = %d, want 32", got)
	}
	if got := unsafe.Offsetof(m.rxBuf); got != 8 {
		t.Errorf("offsetof(rxBuf) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(m.length); got != 16 {
		t.Errorf("offsetof(length) = %d, want 16", got)
	}
	if got := unsafe.Offsetof(m.speedHz); got != 20 {
		t.Errorf("offsetof(speedHz) = %d, want 20", got)
	}
	if got := unsafe.Offsetof(m.bitsPerWord); got != 26 {
		t.Errorf("offsetof(bitsPerWord) = %d, want 26", got)
	}
}

// TestSPIIoctlNumbers pins the request numbers against the values
// <linux/spi/spidev.h> produces.
func TestSPIIoctlNumbers(t *testing.T) {
	cases := []struct {
		name string
		got  uint
		want uint
	}{
		{"SPI_IOC_WR_MODE", iow(1, 1), 0x40016b01},
		{"SPI_IOC_WR_BITS_PER_WORD", iow(3, 1), 0x40016b03},
		{"SPI_IOC_WR_MAX_SPEED_HZ", iow(4, 4), 0x40046b04},
		{"SPI_IOC_MESSAGE(1)", iow(0, 32), 0x40206b00},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", c.name, c.got, c.want)
		}
	}
}
