package gpio

import (
	"fmt"
	"sync"
)

// Write records a single Set call against a FakeChip, in order.
type Write struct {
	Offset int
	Level  Level
}

// FakeChip is an in-memory Chip for tests. It is safe for concurrent use.
type FakeChip struct {
	mu        sync.Mutex
	claimed   map[int]bool
	levels    map[int]Level
	inputs    map[int]bool
	readErrs  map[int]error
	writeErrs map[int]error
	writes    []Write
}

// NewFakeChip returns an empty FakeChip with no lines claimed.
func NewFakeChip() *FakeChip {
	return &FakeChip{
		claimed:   make(map[int]bool),
		levels:    make(map[int]Level),
		inputs:    make(map[int]bool),
		readErrs:  make(map[int]error),
		writeErrs: make(map[int]error),
	}
}

// RequestOutput implements Chip.
func (c *FakeChip) RequestOutput(offset int, initial Level) (OutputLine, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.claimed[offset] {
		return nil, fmt.Errorf("gpio: line %d already requested", offset)
	}
	c.claimed[offset] = true
	c.levels[offset] = initial
	return &fakeOutput{chip: c, offset: offset}, nil
}

// RequestInputActiveLowPullUp implements Chip.
func (c *FakeChip) RequestInputActiveLowPullUp(offset int) (InputLine, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.claimed[offset] {
		return nil, fmt.Errorf("gpio: line %d already requested", offset)
	}
	c.claimed[offset] = true
	return &fakeInput{chip: c, offset: offset}, nil
}

// Close implements Chip.
func (c *FakeChip) Close() error { return nil }

// State reports the current level of an output line.
func (c *FakeChip) State(offset int) Level {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.levels[offset]
}

// SetInputActive sets what Active() will report for an input line.
func (c *FakeChip) SetInputActive(offset int, active bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inputs[offset] = active
}

// SetReadError makes Active() on offset return err. Pass nil to clear it.
func (c *FakeChip) SetReadError(offset int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		delete(c.readErrs, offset)
		return
	}
	c.readErrs[offset] = err
}

// SetWriteError makes Set() on offset return err. Pass nil to clear it.
// Used to prove a failing solenoid write does not abandon the rest of a vent.
func (c *FakeChip) SetWriteError(offset int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		delete(c.writeErrs, offset)
		return
	}
	c.writeErrs[offset] = err
}

// Writes returns a copy of every Set call in the order they happened.
func (c *FakeChip) Writes() []Write {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Write, len(c.writes))
	copy(out, c.writes)
	return out
}

// release drops a line's claim so it can be requested again.
func (c *FakeChip) release(offset int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.claimed, offset)
}

type fakeOutput struct {
	chip   *FakeChip
	offset int
	mu     sync.Mutex
	closed bool
}

func (o *fakeOutput) Set(l Level) error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return fmt.Errorf("gpio: line %d is closed", o.offset)
	}
	o.mu.Unlock()

	o.chip.mu.Lock()
	defer o.chip.mu.Unlock()
	// The write is recorded even when it fails: a caller driving a safe state
	// needs to see that the attempt was made.
	o.chip.writes = append(o.chip.writes, Write{Offset: o.offset, Level: l})
	if err := o.chip.writeErrs[o.offset]; err != nil {
		return fmt.Errorf("gpio: set line %d: %w", o.offset, err)
	}
	o.chip.levels[o.offset] = l
	return nil
}

func (o *fakeOutput) Close() error {
	o.mu.Lock()
	if o.closed {
		o.mu.Unlock()
		return nil
	}
	o.closed = true
	o.mu.Unlock()
	o.chip.release(o.offset)
	return nil
}

type fakeInput struct {
	chip   *FakeChip
	offset int
	mu     sync.Mutex
	closed bool
}

func (i *fakeInput) Active() (bool, error) {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return false, fmt.Errorf("gpio: line %d is closed", i.offset)
	}
	i.mu.Unlock()

	i.chip.mu.Lock()
	defer i.chip.mu.Unlock()
	if err := i.chip.readErrs[i.offset]; err != nil {
		return false, fmt.Errorf("gpio: read line %d: %w", i.offset, err)
	}
	return i.chip.inputs[i.offset], nil
}

func (i *fakeInput) Close() error {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return nil
	}
	i.closed = true
	i.mu.Unlock()
	i.chip.release(i.offset)
	return nil
}
