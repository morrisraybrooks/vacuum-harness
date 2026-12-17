//go:build linux

package adc

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Linux spidev ioctl encoding. golang.org/x/sys/unix exports no SPI constants,
// so the numbers are built here from the kernel's _IOC macros, matching
// <linux/spi/spidev.h> and the ioctls MCP3008.cpp issues.
const (
	iocNrBits   = 8
	iocTypeBits = 8
	iocSizeBits = 14
	iocWrite    = 1

	iocNrShift   = 0
	iocTypeShift = iocNrShift + iocNrBits
	iocSizeShift = iocTypeShift + iocTypeBits
	iocDirShift  = iocSizeShift + iocSizeBits

	spiIOCMagic = 'k'
)

// iow builds an _IOW ioctl request number.
func iow(nr, size uintptr) uint {
	return uint(iocWrite<<iocDirShift |
		size<<iocSizeShift |
		spiIOCMagic<<iocTypeShift |
		nr<<iocNrShift)
}

// spiIOCTransfer mirrors struct spi_ioc_transfer from <linux/spi/spidev.h>.
// The field order and widths are load-bearing: the kernel reads this layout.
type spiIOCTransfer struct {
	txBuf       uint64
	rxBuf       uint64
	length      uint32
	speedHz     uint32
	delayUsecs  uint16
	bitsPerWord uint8
	csChange    uint8
	txNBits     uint8
	rxNBits     uint8
	wordDelay   uint8
	pad         uint8
}

// DefaultSPIDevice is the MCP3008's spidev node on the Pi.
const DefaultSPIDevice = "/dev/spidev0.0"

// DefaultSPISpeedHz matches the C++ MCP3008::initialize default.
const DefaultSPISpeedHz = 1000000

// spiReader talks to a real MCP3008 over spidev. Every transfer is serialised:
// one converter on one bus cannot interleave two conversations.
type spiReader struct {
	mu      sync.Mutex
	f       *os.File
	speedHz uint32
	cal     Calibration
	closed  bool

	// tx, rx and msg are heap-allocated once and reused under mu.
	//
	// The kernel is handed these addresses as integers inside msg. Go's
	// unsafe.Pointer rules only guarantee an address stays valid across a
	// uintptr conversion when the conversion happens in the syscall call
	// expression itself, because a goroutine stack can move at any call.
	// Stack arrays would therefore be unsound here: a stack growth between
	// taking the address and the ioctl would hand the kernel a stale pointer,
	// and the kernel would write a conversion result into a dead frame. On
	// this device that reads as a plausible-but-wrong pressure, which is the
	// one failure mode that is not fail-safe. Heap allocation makes the
	// addresses stable.
	tx  *[3]byte
	rx  *[3]byte
	msg *spiIOCTransfer
}

// OpenSPI opens the MCP3008 on the given spidev node.
func OpenSPI(device string, speedHz int) (Reader, error) {
	f, err := os.OpenFile(device, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("adc: open %s: %w", device, err)
	}
	mode := uint8(0) // MCP3008 is SPI mode 0
	if err := ioctlPtr(f.Fd(), iow(1, 1), unsafe.Pointer(&mode)); err != nil {
		f.Close()
		return nil, fmt.Errorf("adc: set spi mode on %s: %w", device, err)
	}
	bits := uint8(8)
	if err := ioctlPtr(f.Fd(), iow(3, 1), unsafe.Pointer(&bits)); err != nil {
		f.Close()
		return nil, fmt.Errorf("adc: set spi bits on %s: %w", device, err)
	}
	if speedHz <= 0 {
		speedHz = DefaultSPISpeedHz
	}
	speed := uint32(speedHz)
	if err := ioctlPtr(f.Fd(), iow(4, 4), unsafe.Pointer(&speed)); err != nil {
		f.Close()
		return nil, fmt.Errorf("adc: set spi speed on %s: %w", device, err)
	}
	return &spiReader{
		f:       f,
		speedHz: speed,
		cal:     DefaultCalibration(),
		tx:      new([3]byte),
		rx:      new([3]byte),
		msg:     new(spiIOCTransfer),
	}, nil
}

func ioctlPtr(fd uintptr, req uint, arg unsafe.Pointer) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, fd, uintptr(req), uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// transfer runs the MCP3008 single-ended conversation, exactly as
// MCP3008::spiTransfer does: send 0x01, 0x80|(channel<<4), 0x00; the 10-bit
// result is the low 2 bits of rx[1] joined with rx[2].
func (r *spiReader) transfer(channel int) (uint16, error) {
	r.tx[0], r.tx[1], r.tx[2] = 0x01, byte(0x80|(channel<<4)), 0x00
	r.rx[0], r.rx[1], r.rx[2] = 0, 0, 0

	*r.msg = spiIOCTransfer{
		txBuf:       uint64(uintptr(unsafe.Pointer(r.tx))),
		rxBuf:       uint64(uintptr(unsafe.Pointer(r.rx))),
		length:      3,
		speedHz:     r.speedHz,
		bitsPerWord: 8,
	}
	// SPI_IOC_MESSAGE(1): one transfer, so the size field is sizeof(struct).
	req := iow(0, unsafe.Sizeof(*r.msg))
	err := ioctlPtr(r.f.Fd(), req, unsafe.Pointer(r.msg))
	// Keep the buffers alive until the kernel has finished with them.
	runtime.KeepAlive(r.tx)
	runtime.KeepAlive(r.rx)
	runtime.KeepAlive(r.msg)
	if err != nil {
		return 0, fmt.Errorf("adc: spi transfer channel %d: %w", channel, err)
	}
	return (uint16(r.rx[1]&0x03) << 8) | uint16(r.rx[2]), nil
}

func (r *spiReader) ReadRaw(channel int) (uint16, error) {
	if err := checkChannel(channel); err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return 0, fmt.Errorf("adc: reader is closed")
	}
	return r.transfer(channel)
}

func (r *spiReader) ReadPressure(channel int) (float64, error) {
	raw, err := r.ReadRaw(channel)
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	cal := r.cal
	r.mu.Unlock()
	return PressureFromRaw(channel, raw, cal.Slope, cal.Offset), nil
}

func (r *spiReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.f.Close()
}
