package sensor

import (
	"path/filepath"
	"testing"
)

func TestMemSensor(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "meminfo"), "MemTotal:       16777216 kB\nMemFree:         4194304 kB\nMemAvailable:    8388608 kB\nBuffers:            512 kB\n")

	s := NewMemSensor()
	total, err := s.Total()
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.Used()
	if err != nil {
		t.Fatal(err)
	}
	free, err := s.Free()
	if err != nil {
		t.Fatal(err)
	}

	wantTotal := uint64(16777216 * 1024) // 16 GiB
	wantUsed := wantTotal - uint64(8388608*1024)
	wantFree := uint64(8388608 * 1024) // 8 GiB
	if total != wantTotal || used != wantUsed || free != wantFree {
		t.Fatalf("got total=%d used=%d free=%d, want total=%d used=%d free=%d",
			total, used, free, wantTotal, wantUsed, wantFree)
	}
}

func TestMemSensorMissingKey(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "meminfo"), "MemTotal:       16777216 kB\nMemFree:         4194304 kB\n")

	if _, err := NewMemSensor().Total(); err == nil {
		t.Fatal("expected error when MemAvailable is missing")
	}
}

func TestMemSensorReadError(t *testing.T) {
	setupProcRoot(t)

	if _, err := NewMemSensor().Total(); err == nil {
		t.Fatal("expected error when meminfo is missing")
	}
}

func TestParseMeminfoValue(t *testing.T) {
	cases := []struct {
		line string
		want uint64
	}{
		{"MemTotal:       16777216 kB", 16777216 * 1024},
		{"MemTotal:  8388608 kB", 8388608 * 1024},
		{"MemTotal: 0 kB", 0},
		{"", 0},
		{"MemTotal: nope kB", 0},
	}
	for _, c := range cases {
		if got := parseMeminfoValue(c.line); got != c.want {
			t.Fatalf("parseMeminfoValue(%q) = %d, want %d", c.line, got, c.want)
		}
	}
}
