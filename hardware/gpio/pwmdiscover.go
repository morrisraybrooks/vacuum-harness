package gpio

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FindPWMChip reports which pwmchip under /sys/class/pwm to use.
//
// The index is not stable across Raspberry Pi models: a Pi 4 exposes the GPIO
// PWM as pwmchip0, while a Pi 5 drives it through the RP1 and exposes several
// chips of which the GPIO one is not index 0. Hardcoding 0 therefore works on
// one board and silently addresses the wrong peripheral on another.
//
// Driving the wrong peripheral is the reason this refuses to guess. When more
// than one candidate exists it returns an error naming PUMP_PWM_CHIP rather
// than picking one, because the cost of being wrong here is energizing
// something nobody asked to energize.
func FindPWMChip() (int, error) { return FindPWMChipAt(SysfsRoot) }

// FindPWMChipAt is FindPWMChip rooted at an arbitrary directory, for tests.
func FindPWMChipAt(root string) (int, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, fmt.Errorf("gpio: no PWM chips at %s (is dtoverlay=pwm set?): %w", root, err)
	}

	var found []int
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "pwmchip") {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimPrefix(name, "pwmchip"))
		if err != nil {
			continue
		}
		// A chip with no channels cannot be the one driving a pin.
		b, err := os.ReadFile(filepath.Join(root, name, "npwm"))
		if err != nil {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || n < 1 {
			continue
		}
		found = append(found, idx)
	}
	sort.Ints(found)

	switch len(found) {
	case 0:
		return 0, fmt.Errorf(
			"gpio: no usable PWM chip under %s. On a Raspberry Pi this means "+
				"dtoverlay=pwm is missing from config.txt, or the board has not "+
				"been rebooted since it was added", root)
	case 1:
		return found[0], nil
	default:
		return 0, fmt.Errorf(
			"gpio: %d PWM chips under %s (%v) and no way to tell which drives "+
				"the pump pin. Refusing to guess, because the wrong one would "+
				"drive the wrong peripheral. Set PUMP_PWM_CHIP to the right "+
				"index and PUMP_PWM_CHANNEL if it is not 0",
			len(found), root, found)
	}
}

// PumpPWMFromEnv resolves the pump's PWM chip and channel: the PUMP_PWM_CHIP
// and PUMP_PWM_CHANNEL environment variables when set, otherwise discovery
// for the chip and defaultChannel for the channel.
func PumpPWMFromEnv(defaultChannel int) (chip, channel int, err error) {
	channel = defaultChannel
	if v := strings.TrimSpace(os.Getenv("PUMP_PWM_CHANNEL")); v != "" {
		channel, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, fmt.Errorf("gpio: PUMP_PWM_CHANNEL %q is not a number: %w", v, err)
		}
	}
	if v := strings.TrimSpace(os.Getenv("PUMP_PWM_CHIP")); v != "" {
		chip, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, fmt.Errorf("gpio: PUMP_PWM_CHIP %q is not a number: %w", v, err)
		}
		return chip, channel, nil
	}
	chip, err = FindPWMChip()
	return chip, channel, err
}
