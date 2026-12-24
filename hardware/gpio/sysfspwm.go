package gpio

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// SysfsRoot is where the kernel exposes PWM channels.
const SysfsRoot = "/sys/class/pwm"

// DefaultPWMPeriod is the period used for the pump channel when none is
// given. 20ms (50 Hz) is a conservative starting point for a DC pump driven
// through an L293D; it is a hardware characteristic of the driver and pump,
// so it is settable rather than fixed.
const DefaultPWMPeriod = 20 * time.Millisecond

// exportSettleTimeout bounds the wait for udev to create the channel's
// attribute files after export. Without it, an Open racing udev sees the
// directory but not yet writable attributes.
const exportSettleTimeout = 2 * time.Second

// SysfsPWM is a hardware PWM channel driven through /sys/class/pwm.
//
// IMPORTANT: this code has never run against a real PWM peripheral. There is
// no hardware on the development machine, so every test below exercises the
// file protocol against a temp directory. The sysfs layout and the kernel's
// ordering requirements are taken from the kernel's pwm sysfs documentation,
// not from observation.
//
// It requires dtoverlay=pwm on the Pi, and it is Pi-only: pwmchip numbering
// does not carry to other boards.
type SysfsPWM struct {
	mu     sync.Mutex
	dir    string
	chipD  string
	period time.Duration
	duty   float64
	closed bool
}

var _ PWMLine = (*SysfsPWM)(nil)

// OpenSysfsPWM claims a hardware PWM channel under /sys/class/pwm.
func OpenSysfsPWM(chip, channel int, period time.Duration) (*SysfsPWM, error) {
	return OpenSysfsPWMAt(SysfsRoot, chip, channel, period)
}

// OpenSysfsPWMAt is OpenSysfsPWM rooted at an arbitrary directory, so the
// file protocol can be tested without a PWM peripheral present.
func OpenSysfsPWMAt(root string, chip, channel int, period time.Duration) (*SysfsPWM, error) {
	if period <= 0 {
		return nil, fmt.Errorf("gpio: PWM period must be positive, got %v", period)
	}
	chipD := filepath.Join(root, fmt.Sprintf("pwmchip%d", chip))
	if _, err := os.Stat(chipD); err != nil {
		// This is the path a dev machine takes, and it is why the caller falls
		// back to dry-run rather than pretending to be live.
		return nil, fmt.Errorf("gpio: no PWM chip at %s (dtoverlay=pwm missing?): %w", chipD, err)
	}

	dir := filepath.Join(chipD, fmt.Sprintf("pwm%d", channel))
	if _, err := os.Stat(dir); err != nil {
		// Not exported yet. Exporting twice reports EBUSY/EEXIST, which is
		// success for our purposes: the channel exists either way.
		if werr := writeFileString(filepath.Join(chipD, "export"), strconv.Itoa(channel)); werr != nil {
			if !isAlreadyExported(werr) {
				return nil, fmt.Errorf("gpio: export PWM channel %d: %w", channel, werr)
			}
		}
		if err := waitForDir(dir, exportSettleTimeout); err != nil {
			return nil, fmt.Errorf("gpio: PWM channel %d did not appear after export: %w", channel, err)
		}
	}

	p := &SysfsPWM{dir: dir, chipD: chipD, period: period}

	// Quiet the channel before reconfiguring it. Close never unexports, and
	// neither does a crash, so "already exported, still enabled, duty
	// standing" is the normal state on any run after the first. The kernel
	// rejects a polarity write while the channel is enabled, and a period
	// smaller than the standing duty — so without this, the live path would
	// come up once and then fail on every later boot, falling back to dry-run
	// with no obvious cause.
	//
	// Errors are ignored: on a freshly exported channel these attributes may
	// not accept a write yet, and that case is fine.
	_ = p.write("enable", "0")
	_ = p.write("duty_cycle", "0")

	// Period must be written before duty_cycle: the kernel rejects a duty
	// cycle larger than the current period, and a fresh channel's period is 0.
	if err := p.write("period", strconv.FormatInt(period.Nanoseconds(), 10)); err != nil {
		return nil, fmt.Errorf("gpio: set PWM period: %w", err)
	}
	if err := p.write("duty_cycle", "0"); err != nil {
		return nil, fmt.Errorf("gpio: zero PWM duty: %w", err)
	}
	if err := p.write("polarity", "normal"); err != nil {
		return nil, fmt.Errorf("gpio: set PWM polarity: %w", err)
	}
	if err := p.write("enable", "1"); err != nil {
		return nil, fmt.Errorf("gpio: enable PWM channel: %w", err)
	}
	return p, nil
}

// SetDuty writes the clamped fraction of the period, in nanoseconds.
func (p *SysfsPWM) SetDuty(fraction float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("gpio: PWM channel closed")
	}
	f := ClampDuty(fraction)
	ns := int64(math.Round(f * float64(p.period.Nanoseconds())))
	if err := p.write("duty_cycle", strconv.FormatInt(ns, 10)); err != nil {
		return fmt.Errorf("gpio: set PWM duty: %w", err)
	}
	p.duty = f
	return nil
}

// Duty reports the last duty successfully written.
func (p *SysfsPWM) Duty() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.duty
}

// Close zeroes the duty, disables the channel and releases it.
//
// Duty is zeroed before the channel is disabled so that a channel left
// exported by a crash is found at zero rather than at its last amplitude.
func (p *SysfsPWM) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	var errs []error
	if err := p.write("duty_cycle", "0"); err != nil {
		errs = append(errs, err)
	}
	if err := p.write("enable", "0"); err != nil {
		errs = append(errs, err)
	}
	p.duty = 0
	p.closed = true
	return errors.Join(errs...)
}

func (p *SysfsPWM) write(attr, value string) error {
	return writeFileString(filepath.Join(p.dir, attr), value)
}

func writeFileString(path, value string) error {
	return os.WriteFile(path, []byte(value), 0o644)
}

func waitForDir(dir string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(dir); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			_, err := os.Stat(dir)
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// isAlreadyExported reports whether err is the kernel's answer to exporting a
// PWM channel that is already exported. Both spellings are success for us:
// the channel exists either way.
func isAlreadyExported(err error) bool {
	return errors.Is(err, os.ErrExist) || errors.Is(err, syscall.EBUSY)
}
