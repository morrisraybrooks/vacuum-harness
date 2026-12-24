package monitoring

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeHost builds a directory that looks like the parts of /sys and /proc
// this package reads, so the tests run anywhere - including the x86 machine
// this is developed on, which has no Pi thermal zone.
func fakeHost(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", full, err)
		}
	}
	return root
}

func TestCPUTemperatureIsReadInDegrees(t *testing.T) {
	// The kernel reports millidegrees.
	root := fakeHost(t, map[string]string{
		"sys/class/thermal/thermal_zone0/temp": "58312\n",
	})

	v := ReadVitals(root)
	if !v.CPUTempAvailable {
		t.Fatal("the temperature was not read at all")
	}
	if v.CPUTempC < 58.3 || v.CPUTempC > 58.4 {
		t.Errorf("CPUTempC = %v, want about 58.3", v.CPUTempC)
	}
}

// A Pi throttles hard around 80C and the session should know before then.
func TestAHotCPUIsFlagged(t *testing.T) {
	root := fakeHost(t, map[string]string{
		"sys/class/thermal/thermal_zone0/temp": "82000\n",
	})

	v := ReadVitals(root)
	if !v.CPUHot {
		t.Errorf("CPUHot = false at %.1fC, want true", v.CPUTempC)
	}
}

func TestACoolCPUIsNotFlagged(t *testing.T) {
	root := fakeHost(t, map[string]string{
		"sys/class/thermal/thermal_zone0/temp": "45000\n",
	})

	v := ReadVitals(root)
	if v.CPUHot {
		t.Errorf("CPUHot = true at %.1fC, want false", v.CPUTempC)
	}
}

// The dev machine has no thermal zone. A missing file is "not available",
// never a fabricated zero that reads as a very cold CPU.
func TestMissingVitalsAreReportedUnavailableNotZero(t *testing.T) {
	root := fakeHost(t, map[string]string{})

	v := ReadVitals(root)
	if v.CPUTempAvailable {
		t.Error("CPUTempAvailable = true with no thermal zone present")
	}
	if v.MemAvailable {
		t.Error("MemAvailable = true with no /proc/meminfo present")
	}
	if v.LoadAvailable {
		t.Error("LoadAvailable = true with no /proc/loadavg present")
	}
	// And nothing may be presented as a reading.
	if v.CPUHot || v.MemLow {
		t.Error("a warning was raised from readings that were never taken")
	}
}

func TestMemoryIsReadAndLowMemoryIsFlagged(t *testing.T) {
	// MemAvailable is what actually matters, not MemFree.
	root := fakeHost(t, map[string]string{
		"proc/meminfo": "MemTotal:        4000000 kB\nMemFree:          100000 kB\nMemAvailable:     120000 kB\n",
	})

	v := ReadVitals(root)
	if !v.MemAvailable {
		t.Fatal("memory was not read")
	}
	if v.MemTotalMB < 3900 || v.MemTotalMB > 3910 {
		t.Errorf("MemTotalMB = %v, want about 3906", v.MemTotalMB)
	}
	if !v.MemLow {
		t.Errorf("MemLow = false with %.0f MB of %.0f MB available, want true", v.MemAvailMB, v.MemTotalMB)
	}
}

func TestPlentyOfMemoryIsNotFlagged(t *testing.T) {
	root := fakeHost(t, map[string]string{
		"proc/meminfo": "MemTotal:        4000000 kB\nMemFree:         2000000 kB\nMemAvailable:    3000000 kB\n",
	})

	v := ReadVitals(root)
	if v.MemLow {
		t.Errorf("MemLow = true with %.0f MB available", v.MemAvailMB)
	}
}

func TestLoadAverageIsRead(t *testing.T) {
	root := fakeHost(t, map[string]string{
		"proc/loadavg": "0.52 0.41 0.38 1/231 1234\n",
	})

	v := ReadVitals(root)
	if !v.LoadAvailable {
		t.Fatal("the load average was not read")
	}
	if v.Load1 < 0.51 || v.Load1 > 0.53 {
		t.Errorf("Load1 = %v, want 0.52", v.Load1)
	}
}

// Garbage in a kernel file must not be read as a number.
func TestUnparseableVitalsAreNotTreatedAsReadings(t *testing.T) {
	root := fakeHost(t, map[string]string{
		"sys/class/thermal/thermal_zone0/temp": "not-a-number\n",
		"proc/loadavg":                         "garbage\n",
	})

	v := ReadVitals(root)
	if v.CPUTempAvailable {
		t.Error("an unparseable temperature was reported as a reading")
	}
	if v.LoadAvailable {
		t.Error("an unparseable load average was reported as a reading")
	}
}

// Whatever is missing, reading vitals must not panic or block.
func TestReadVitalsIsSafeOnAnEmptyRoot(t *testing.T) {
	v := ReadVitals(filepath.Join(t.TempDir(), "does-not-exist"))
	if v.CPUTempAvailable || v.MemAvailable || v.LoadAvailable {
		t.Error("readings were reported from a root that does not exist")
	}
}

// Disk is read through an injectable hook so a nearly full filesystem can be
// tested without filling a real one.
func withDiskUsage(t *testing.T, total, free uint64, ok bool) {
	t.Helper()
	prev := diskUsage
	diskUsage = func(string) (uint64, uint64, bool) { return total, free, ok }
	t.Cleanup(func() { diskUsage = prev })
}

func TestDiskSpaceIsReadAndALowDiskIsFlagged(t *testing.T) {
	const gb = uint64(1024 * 1024 * 1024)
	withDiskUsage(t, 100*gb, 4*gb, true)

	v := ReadVitals(t.TempDir())
	if !v.DiskAvailable {
		t.Fatal("the disk was not read")
	}
	if v.DiskTotalGB < 99 || v.DiskTotalGB > 101 {
		t.Errorf("DiskTotalGB = %v, want about 100", v.DiskTotalGB)
	}
	if !v.DiskLow {
		t.Errorf("DiskLow = false with %.0f GB of %.0f GB free, want true", v.DiskFreeGB, v.DiskTotalGB)
	}
}

func TestPlentyOfDiskIsNotFlagged(t *testing.T) {
	const gb = uint64(1024 * 1024 * 1024)
	withDiskUsage(t, 100*gb, 60*gb, true)

	v := ReadVitals(t.TempDir())
	if v.DiskLow {
		t.Errorf("DiskLow = true with %.0f GB free", v.DiskFreeGB)
	}
}

func TestAnUnreadableDiskIsNotReportedAsFull(t *testing.T) {
	withDiskUsage(t, 0, 0, false)

	v := ReadVitals(t.TempDir())
	if v.DiskAvailable {
		t.Error("DiskAvailable = true when the filesystem could not be read")
	}
	if v.DiskLow {
		t.Error("DiskLow = true from a reading that was never taken: an unreadable disk must not look full")
	}
}
