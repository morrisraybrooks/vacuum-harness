package monitoring

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Thresholds for the host warnings. A Raspberry Pi begins throttling in the
// low 80s, so 80C is the point at which a session should already know.
const (
	CPUHotC        = 80.0
	MemLowPercent  = 10.0
	DiskLowPercent = 10.0
)

// Vitals is a snapshot of host health.
//
// Every reading carries its own Available flag. A missing or unreadable
// kernel file means "not available", never a fabricated zero: a zero
// temperature would read as a very cold CPU and a zero disk as a full one,
// and either would be a lie told confidently.
type Vitals struct {
	CPUTempAvailable bool
	CPUTempC         float64
	CPUHot           bool

	MemAvailable bool
	MemTotalMB   float64
	MemAvailMB   float64
	MemLow       bool

	LoadAvailable bool
	Load1         float64
	Load5         float64
	Load15        float64

	UptimeAvailable bool
	UptimeSeconds   float64

	DiskAvailable bool
	DiskTotalGB   float64
	DiskFreeGB    float64
	DiskLow       bool
}

// diskUsage reports total and free bytes for the filesystem holding path.
// It is a variable so tests can supply a filesystem that is nearly full
// without having to fill a real one.
var diskUsage = func(path string) (totalBytes, freeBytes uint64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, false
	}
	bs := uint64(st.Bsize)
	return st.Blocks * bs, st.Bavail * bs, true
}

// ReadVitals reads host vitals from the filesystem rooted at root. Pass "/"
// for the real host; tests pass a directory holding fake kernel files, which
// is what lets this be verified on a machine with no thermal zone.
func ReadVitals(root string) Vitals {
	var v Vitals

	if milli, ok := readFloat(filepath.Join(root, "sys/class/thermal/thermal_zone0/temp")); ok {
		v.CPUTempAvailable = true
		v.CPUTempC = milli / 1000.0
		v.CPUHot = v.CPUTempC >= CPUHotC
	}

	if total, avail, ok := readMeminfo(filepath.Join(root, "proc/meminfo")); ok {
		v.MemAvailable = true
		v.MemTotalMB = total
		v.MemAvailMB = avail
		if total > 0 {
			v.MemLow = (avail/total)*100.0 < MemLowPercent
		}
	}

	if l1, l5, l15, ok := readLoadavg(filepath.Join(root, "proc/loadavg")); ok {
		v.LoadAvailable = true
		v.Load1, v.Load5, v.Load15 = l1, l5, l15
	}

	if up, ok := readFloat(filepath.Join(root, "proc/uptime")); ok {
		v.UptimeAvailable = true
		v.UptimeSeconds = up
	}

	// Disk is measured where the data actually lands. On the Pi that is the
	// drive this is running from, which is the one that fills up.
	if total, free, ok := diskUsage(root); ok && total > 0 {
		const gb = 1024 * 1024 * 1024
		v.DiskAvailable = true
		v.DiskTotalGB = float64(total) / gb
		v.DiskFreeGB = float64(free) / gb
		v.DiskLow = (float64(free)/float64(total))*100.0 < DiskLowPercent
	}

	return v
}

// readFloat reads the first whitespace-separated field of a file as a float.
// A missing file, an unreadable one, or a field that is not a number all
// report not-ok rather than zero.
func readFloat(path string) (float64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0, false
	}
	f, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// readMeminfo returns total and available memory in MB. It uses
// MemAvailable, not MemFree: free memory excludes reclaimable cache and so
// understates what a process can actually get.
func readMeminfo(path string) (totalMB, availMB float64, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, false
	}

	var haveTotal, haveAvail bool
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kb, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			totalMB, haveTotal = kb/1024.0, true
		case "MemAvailable":
			availMB, haveAvail = kb/1024.0, true
		}
	}

	return totalMB, availMB, haveTotal && haveAvail
}

// readLoadavg reads the three load figures.
func readLoadavg(path string) (l1, l5, l15 float64, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, 0, false
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 3 {
		return 0, 0, 0, false
	}
	var vals [3]float64
	for i := 0; i < 3; i++ {
		f, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return 0, 0, 0, false
		}
		vals[i] = f
	}
	return vals[0], vals[1], vals[2], true
}
