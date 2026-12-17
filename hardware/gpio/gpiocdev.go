//go:build linux

package gpio

import (
	"fmt"
	"strings"
	"sync"

	"github.com/warthog618/go-gpiocdev"
)

// OpenChip opens a GPIO character device. path may be a full device path such
// as /dev/gpiochip0 or a bare chip name such as gpiochip0. consumer is the
// string the kernel reports as the line's owner; the C++ implementation used
// "VacuumController-EmergencyStop" and keeping it makes `gpioinfo` output
// comparable across the migration.
func OpenChip(path string, consumer string) (Chip, error) {
	name := strings.TrimPrefix(path, "/dev/")
	c, err := gpiocdev.NewChip(name, gpiocdev.WithConsumer(consumer))
	if err != nil {
		return nil, fmt.Errorf("gpio: open chip %q: %w", path, err)
	}
	return &cdevChip{chip: c, consumer: consumer}, nil
}

type cdevChip struct {
	chip     *gpiocdev.Chip
	consumer string
}

func (c *cdevChip) RequestOutput(offset int, initial Level) (OutputLine, error) {
	v := 0
	if initial {
		v = 1
	}
	l, err := c.chip.RequestLine(offset,
		gpiocdev.AsOutput(v),
		gpiocdev.WithConsumer(c.consumer),
	)
	if err != nil {
		return nil, fmt.Errorf("gpio: request output %d: %w", offset, err)
	}
	return &cdevOutput{line: l, offset: offset}, nil
}

func (c *cdevChip) RequestInputActiveLowPullUp(offset int) (InputLine, error) {
	l, err := c.chip.RequestLine(offset,
		gpiocdev.AsInput,
		gpiocdev.AsActiveLow,
		gpiocdev.WithPullUp,
		gpiocdev.WithConsumer(c.consumer),
	)
	if err != nil {
		return nil, fmt.Errorf("gpio: request input %d: %w", offset, err)
	}
	return &cdevInput{line: l, offset: offset}, nil
}

func (c *cdevChip) Close() error { return c.chip.Close() }

// cdevOutput serialises writes: the vent sequence and any later control loop
// may drive the same line from different goroutines.
type cdevOutput struct {
	mu     sync.Mutex
	line   *gpiocdev.Line
	offset int
}

func (o *cdevOutput) Set(l Level) error {
	v := 0
	if l {
		v = 1
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.line.SetValue(v); err != nil {
		return fmt.Errorf("gpio: set line %d: %w", o.offset, err)
	}
	return nil
}

func (o *cdevOutput) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.line.Close()
}

// cdevInput serialises reads: the button watcher polls this line while the
// reset handler reads it on demand (ledger Ruling P1).
type cdevInput struct {
	mu     sync.Mutex
	line   *gpiocdev.Line
	offset int
}

func (i *cdevInput) Active() (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	v, err := i.line.Value()
	if err != nil {
		return false, fmt.Errorf("gpio: read line %d: %w", i.offset, err)
	}
	// The line is requested active-low, so the kernel already reports 1 for
	// "pressed" (pulled to ground).
	return v == 1, nil
}

func (i *cdevInput) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.line.Close()
}
