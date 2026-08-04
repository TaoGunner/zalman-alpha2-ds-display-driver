package sensor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MemSensor reads system RAM sizes from /proc/meminfo.
type MemSensor interface {
	// Total returns the total RAM size in bytes.
	Total() (uint64, error)

	// Used returns the used RAM in bytes (Total − MemAvailable).
	Used() (uint64, error)

	// Free returns the available RAM in bytes (MemAvailable, includes cache/buffers).
	Free() (uint64, error)
}

type memSensor struct{}

// NewMemSensor creates a MemSensor that reads /proc/meminfo on demand.
func NewMemSensor() MemSensor {
	return &memSensor{}
}

func (s *memSensor) Total() (uint64, error) {
	m, err := parseMeminfo()
	if err != nil {
		return 0, err
	}
	return m.total, nil
}

func (s *memSensor) Used() (uint64, error) {
	m, err := parseMeminfo()
	if err != nil {
		return 0, err
	}
	return m.total - m.available, nil
}

func (s *memSensor) Free() (uint64, error) {
	m, err := parseMeminfo()
	if err != nil {
		return 0, err
	}
	return m.available, nil
}

type meminfo struct {
	total     uint64 // MemTotal in bytes
	available uint64 // MemAvailable in bytes
}

// parseMeminfo reads /proc/meminfo once and extracts the needed keys.
// Prefixes are matched with ":" to avoid collisions between key names.
func parseMeminfo() (meminfo, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, "meminfo"))
	if err != nil {
		return meminfo{}, fmt.Errorf("read meminfo: %w", err)
	}
	var m meminfo
	var found int
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			m.total = parseMeminfoValue(line)
			found++
		case strings.HasPrefix(line, "MemAvailable:"):
			m.available = parseMeminfoValue(line)
			found++
		}
		if found == 2 {
			break
		}
	}
	if found < 2 {
		return meminfo{}, errors.New("MemTotal or MemAvailable not found in meminfo")
	}
	return m, nil
}

// parseMeminfoValue extracts the value in kB from a line like
// "MemTotal:  16777216 kB" and converts it to bytes.
func parseMeminfoValue(line string) uint64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return v * 1024 // kB → bytes
}
