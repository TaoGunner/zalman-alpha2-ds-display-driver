package sensor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CpuSensor reads CPU parameters: model name, temperature and load.
type CpuSensor interface {
	// Name returns the CPU model from /proc/cpuinfo ("model name").
	Name() (string, error)

	// Temperature returns the CPU temperature in °C (sysfs hwmon or thermal_zone).
	Temperature() (float64, error)

	// Load returns the CPU load in percent (0–100), computed from the
	// /proc/stat delta. The first call returns 0 — a baseline is needed.
	Load() (float64, error)
}

type cpuSensor struct {
	path string

	mu        sync.Mutex
	prevIdle  uint64
	prevTotal uint64
	prevTime  time.Time
}

var cpuDrivers = map[string]bool{
	"k10temp":  true, // AMD
	"coretemp": true, // Intel
	"zenpower": true, // AMD (community)
}

var cpuLabels = []string{"Package", "Tdie", "Tctl", "Tcore"}

// NewCpuSensor creates a CpuSensor by detecting the best temperature source.
// Prefers the kernel x86_pkg_temp thermal zone, falls back to hwmon (k10temp/zenpower/coretemp).
func NewCpuSensor() (CpuSensor, error) {
	path, zoneErr := findThermalZone()
	if zoneErr == nil {
		return &cpuSensor{path: path}, nil
	}
	path, hwErr := findHwmonCPU()
	if hwErr == nil {
		return &cpuSensor{path: path}, nil
	}
	return nil, errors.Join(zoneErr, hwErr)
}

// Name reads the CPU model from /proc/cpuinfo.
func (s *cpuSensor) Name() (string, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, "cpuinfo"))
	if err != nil {
		return "", fmt.Errorf("read cpuinfo: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "model name") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1]), nil
			}
		}
	}
	return "", errors.New("model name not found in cpuinfo")
}

func (s *cpuSensor) Temperature() (float64, error) {
	return readTemp(s.path)
}

// Load computes the CPU load from the /proc/stat delta between calls:
// (totalDelta − idleDelta) / totalDelta × 100.
func (s *cpuSensor) Load() (float64, error) {
	idle, total, err := readCpuStat()
	if err != nil {
		return 0, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	// First call — store the baseline and return 0.
	if s.prevTotal == 0 {
		s.prevIdle = idle
		s.prevTotal = total
		s.prevTime = now
		return 0, nil
	}

	// Do not sample more often than 50 ms — too frequent polls add noise.
	if now.Sub(s.prevTime).Seconds() < 0.05 {
		return 0, nil
	}

	dIdle := idle - s.prevIdle
	dTotal := total - s.prevTotal

	s.prevIdle = idle
	s.prevTotal = total
	s.prevTime = now

	if dTotal == 0 {
		return 0, nil
	}
	return float64(dTotal-dIdle) / float64(dTotal) * 100, nil
}

// readCpuStat parses the "cpu " line of /proc/stat.
//
// Fields (indices after "cpu"): 0:user 1:nice 2:system 3:idle 4:iowait
// 5:irq 6:softirq 7:steal 8:guest 9:guest_nice.
//
// guest/guest_nice are already included in user/nice and are not summed again.
// iowait counts toward idle — it is I/O wait time when no process runs.
func readCpuStat() (idle uint64, total uint64, err error) {
	data, err := os.ReadFile(filepath.Join(procRoot, "stat"))
	if err != nil {
		return 0, 0, fmt.Errorf("read stat: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)
		// Minimum 8 fields: cpu user nice system idle iowait irq softirq steal.
		if len(fields) < 8 {
			return 0, 0, fmt.Errorf("unexpected /proc/stat format")
		}
		vals := make([]uint64, len(fields)-1)
		for i := 1; i < len(fields); i++ {
			v, e := strconv.ParseUint(fields[i], 10, 64)
			if e != nil {
				return 0, 0, fmt.Errorf("parse /proc/stat: %w", e)
			}
			vals[i-1] = v
		}
		// Sum only user(0)–steal(7), excluding guest(8)/guest_nice(9).
		for i := range 8 {
			total += vals[i]
		}
		// idle = idle(3) + iowait(4).
		idle = vals[3] + vals[4]
		return idle, total, nil
	}
	return 0, 0, errors.New("cpu line not found in /proc/stat")
}

// findThermalZone scans sysfs thermal_zone*/type for x86_pkg_temp.
func findThermalZone() (string, error) {
	matches, err := filepath.Glob(filepath.Join(sysRoot, "class", "thermal", "thermal_zone*", "temp"))
	if err != nil {
		return "", fmt.Errorf("glob thermal zones: %w", err)
	}
	for _, tempPath := range matches {
		typePath := strings.TrimSuffix(tempPath, "temp") + "type"
		data, err := os.ReadFile(typePath)
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(data)) != "x86_pkg_temp" {
			continue
		}
		if _, err := readTemp(tempPath); err == nil {
			return tempPath, nil
		}
	}
	return "", errors.New("no x86_pkg_temp thermal zone found")
}

// findHwmonCPU scans sysfs hwmon/ for a known CPU driver and best temp label.
func findHwmonCPU() (string, error) {
	dirs, err := filepath.Glob(filepath.Join(sysRoot, "class", "hwmon", "hwmon*"))
	if err != nil {
		return "", fmt.Errorf("glob hwmon: %w", err)
	}
	for _, dir := range dirs {
		nameData, err := os.ReadFile(filepath.Join(dir, "name"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(nameData))
		if !cpuDrivers[name] {
			continue
		}
		if path := findBestTempByLabels(dir, cpuLabels); path != "" {
			return path, nil
		}
	}
	return "", errors.New("no hwmon CPU sensor found")
}
