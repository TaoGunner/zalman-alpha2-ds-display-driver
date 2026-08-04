package sensor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// sysRoot is the sysfs mount point. Overridden in tests to a temp dir.
var sysRoot = "/sys"

// procRoot is the procfs mount point. Overridden in tests to a temp dir.
var procRoot = "/proc"

// findBestTempByLabels picks the first valid temp*_input whose label matches
// a priority, falling back to temp1_input.
func findBestTempByLabels(dir string, priorities []string) string {
	labels, _ := filepath.Glob(filepath.Join(dir, "temp*_label"))
	for _, want := range priorities {
		for _, labelPath := range labels {
			data, err := os.ReadFile(labelPath)
			if err != nil {
				continue
			}
			label := strings.TrimSpace(string(data))
			if !strings.Contains(label, want) {
				continue
			}
			inputPath := strings.TrimSuffix(labelPath, "_label") + "_input"
			if _, err := readTemp(inputPath); err == nil {
				return inputPath
			}
		}
	}
	fallback := filepath.Join(dir, "temp1_input")
	if _, err := readTemp(fallback); err == nil {
		return fallback
	}
	return ""
}

// readTemp reads a millidegree temperature source and validates it.
func readTemp(path string) (float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	milli, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	temp := float64(milli) / 1000.0
	if temp == 0 || temp < -10 || temp > 150 {
		return 0, fmt.Errorf("temperature out of range: %.1f", temp)
	}
	return temp, nil
}
