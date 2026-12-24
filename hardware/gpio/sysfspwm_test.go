package gpio_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/morris/vacuum-agents/hardware/gpio"
)

// pwmTree builds a temp directory shaped like /sys/class/pwm, so the file
// protocol can be tested on a machine with no PWM peripheral.
func pwmTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	chip := filepath.Join(root, "pwmchip0")
	if err := os.MkdirAll(filepath.Join(chip, "pwm0"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"export", "unexport"} {
		if err := os.WriteFile(filepath.Join(chip, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"period", "duty_cycle", "enable", "polarity"} {
		if err := os.WriteFile(filepath.Join(chip, "pwm0", f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readPWMFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSysfsPWMWritesDutyAsNanoseconds(t *testing.T) {
	root := pwmTree(t)
	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("OpenSysfsPWMAt: %v", err)
	}
	defer p.Close()
	if err := p.SetDuty(0.25); err != nil {
		t.Fatal(err)
	}
	// 25% of 20ms, in nanoseconds.
	if got := readPWMFile(t, root, "pwmchip0/pwm0/duty_cycle"); got != "5000000" {
		t.Fatalf("duty_cycle = %q, want %q", got, "5000000")
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/period"); got != "20000000" {
		t.Fatalf("period = %q, want %q", got, "20000000")
	}
}

func TestSysfsPWMMissingChipErrors(t *testing.T) {
	if _, err := gpio.OpenSysfsPWMAt(t.TempDir(), 0, 0, 20*time.Millisecond); err == nil {
		t.Fatal("OpenSysfsPWMAt with no pwmchip0 = nil, want error")
	}
}

func TestSysfsPWMEnablesOnOpen(t *testing.T) {
	root := pwmTree(t)
	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if got := readPWMFile(t, root, "pwmchip0/pwm0/enable"); got != "1" {
		t.Fatalf("enable = %q, want %q", got, "1")
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/polarity"); got != "normal" {
		t.Fatalf("polarity = %q, want %q", got, "normal")
	}
}

func TestSysfsPWMCloseZeroesAndDisables(t *testing.T) {
	root := pwmTree(t)
	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetDuty(0.9); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/duty_cycle"); got != "0" {
		t.Fatalf("duty_cycle after Close = %q, want %q", got, "0")
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/enable"); got != "0" {
		t.Fatalf("enable after Close = %q, want %q", got, "0")
	}
}

func TestSysfsPWMClampsAndReportsDuty(t *testing.T) {
	root := pwmTree(t)
	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.SetDuty(2.5); err != nil {
		t.Fatal(err)
	}
	if p.Duty() != 1 {
		t.Fatalf("Duty() = %v after SetDuty(2.5), want 1", p.Duty())
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/duty_cycle"); got != "20000000" {
		t.Fatalf("duty_cycle = %q, want full period %q", got, "20000000")
	}
}

// TestSysfsPWMReopenAlreadyExportedChannel is the normal case on a real
// device: Close never unexports, so after any previous run the channel
// exists, is still enabled, and may hold a non-zero duty. The kernel rejects
// a polarity write while the channel is enabled, and a period smaller than
// the standing duty, so a reopen must quiet the channel before reconfiguring.
//
// A tempdir accepts every write, so this cannot prove the kernel would have
// accepted the sequence — only that the reopen quiets the channel and ends
// in the right state. The ordering itself is enforced in code and remains
// unverified until this runs on hardware.
func TestSysfsPWMReopenAlreadyExportedChannel(t *testing.T) {
	root := pwmTree(t)
	ch := filepath.Join(root, "pwmchip0", "pwm0")
	// Leave it as a previous run would: enabled, duty standing.
	for f, v := range map[string]string{
		"enable": "1", "duty_cycle": "18000000", "period": "20000000",
	} {
		if err := os.WriteFile(filepath.Join(ch, f), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	p, err := gpio.OpenSysfsPWMAt(root, 0, 0, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("reopen of an already-exported channel: %v", err)
	}
	defer p.Close()

	if got := readPWMFile(t, root, "pwmchip0/pwm0/duty_cycle"); got != "0" {
		t.Errorf("duty_cycle after reopen = %q, want %q — the standing duty was not cleared", got, "0")
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/polarity"); got != "normal" {
		t.Errorf("polarity after reopen = %q, want %q", got, "normal")
	}
	if got := readPWMFile(t, root, "pwmchip0/pwm0/enable"); got != "1" {
		t.Errorf("enable after reopen = %q, want %q", got, "1")
	}
	if p.Duty() != 0 {
		t.Errorf("Duty() = %v after reopen, want 0", p.Duty())
	}
}
