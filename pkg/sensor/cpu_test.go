package sensor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// setupSysRoot points sysRoot at a temp dir and restores it after the test.
func setupSysRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	old := sysRoot
	sysRoot = root
	t.Cleanup(func() { sysRoot = old })
	return root
}

// setupProcRoot points procRoot at a temp dir and restores it after the test.
func setupProcRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	old := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = old })
	return root
}

// writeSysFile writes a file into the fake sysfs tree, creating parents.
func writeSysFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindThermalZone(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "type"), "x86_pkg_temp\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "temp"), "52000\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone1", "type"), "acpitz\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone1", "temp"), "40000\n")

	path, err := findThermalZone()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "class", "thermal", "thermal_zone0", "temp")
	if path != want {
		t.Fatalf("got %s, want %s", path, want)
	}
}

func TestFindThermalZoneSkipsInvalid(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "type"), "x86_pkg_temp\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "temp"), "0\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone1", "type"), "x86_pkg_temp\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone1", "temp"), "51000\n")

	path, err := findThermalZone()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "class", "thermal", "thermal_zone1", "temp")
	if path != want {
		t.Fatalf("got %s, want %s", path, want)
	}
}

func TestFindThermalZoneNone(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "type"), "acpitz\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "temp"), "40000\n")

	if _, err := findThermalZone(); err == nil {
		t.Fatal("expected error when no x86_pkg_temp zone")
	}
}

func TestFindHwmonCPU(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "name"), "k10temp\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_label"), "Tctl\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_input"), "52000\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "temp1_input"), "45000\n")

	path, err := findHwmonCPU()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_input")
	if path != want {
		t.Fatalf("got %s, want %s", path, want)
	}
}

func TestFindHwmonCPUNone(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon2", "temp1_input"), "45000\n")

	if _, err := findHwmonCPU(); err == nil {
		t.Fatal("expected error when no hwmon CPU sensor")
	}
}

func TestNewCpuSensorPrefersThermalZone(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "type"), "x86_pkg_temp\n")
	writeSysFile(t, filepath.Join(root, "class", "thermal", "thermal_zone0", "temp"), "52000\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "name"), "k10temp\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_label"), "Tctl\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_input"), "53000\n")

	s, err := NewCpuSensor()
	if err != nil {
		t.Fatal(err)
	}
	temp, err := s.Temperature()
	if err != nil {
		t.Fatal(err)
	}
	if temp != 52 {
		t.Fatalf("got %v, want 52 (thermal zone should win)", temp)
	}
}

func TestNewCpuSensorFallsBackToHwmon(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "name"), "k10temp\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_label"), "Tctl\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_input"), "53500\n")

	s, err := NewCpuSensor()
	if err != nil {
		t.Fatal(err)
	}
	temp, err := s.Temperature()
	if err != nil {
		t.Fatal(err)
	}
	if temp != 53.5 {
		t.Fatalf("got %v, want 53.5", temp)
	}
}

func TestNewCpuSensorNone(t *testing.T) {
	setupSysRoot(t)

	if _, err := NewCpuSensor(); err == nil {
		t.Fatal("expected error when no CPU sensor found")
	}
}

func TestCpuSensorName(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "cpuinfo"), "processor\t: 0\nvendor_id\t: AuthenticAMD\nmodel name\t: AMD Ryzen 9 9950X3D 16-Core Processor\n")
	writeSysFile(t, filepath.Join(root, "stat"), "cpu  100 0 100 800 0 0 0 0 0 0\n")

	s, err := NewCpuSensor()
	if err != nil {
		t.Skipf("no CPU temperature sensor on this machine: %v", err)
	}
	name, err := s.Name()
	if err != nil {
		t.Fatal(err)
	}
	if name != "AMD Ryzen 9 9950X3D 16-Core Processor" {
		t.Fatalf("got %q, want %q", name, "AMD Ryzen 9 9950X3D 16-Core Processor")
	}
}

func TestCpuSensorNameNotFound(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "cpuinfo"), "processor\t: 0\nvendor_id\t: AuthenticAMD\n")

	if _, err := (&cpuSensor{}).Name(); err == nil {
		t.Fatal("expected error when model name is missing")
	}
}

func TestCpuSensorNameReadError(t *testing.T) {
	setupProcRoot(t)

	if _, err := (&cpuSensor{}).Name(); err == nil {
		t.Fatal("expected error when cpuinfo is missing")
	}
}

func TestReadCpuStat(t *testing.T) {
	root := setupProcRoot(t)
	// user=100 nice=0 system=100 idle=800 iowait=50 → idle=850, total=1050.
	writeSysFile(t, filepath.Join(root, "stat"), "cpu  100 0 100 800 50 0 0 0 0 0\ncpu0  50 0 50 400 25 0 0 0 0 0\n")

	idle, total, err := readCpuStat()
	if err != nil {
		t.Fatal(err)
	}
	if idle != 850 || total != 1050 {
		t.Fatalf("got idle=%d total=%d, want idle=850 total=1050", idle, total)
	}
}

func TestReadCpuStatMissingCpuLine(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "stat"), "cpu0  50 0 50 400 0 0 0 0 0 0\n")

	if _, _, err := readCpuStat(); err == nil {
		t.Fatal("expected error when 'cpu ' line is missing")
	}
}

func TestCpuSensorLoadBaseline(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "stat"), "cpu  100 0 100 800 0 0 0 0 0 0\n")

	s := &cpuSensor{}
	load, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if load != 0 {
		t.Fatalf("first call: got %v, want 0 (baseline)", load)
	}
}

func TestCpuSensorLoadDelta(t *testing.T) {
	root := setupProcRoot(t)
	stat := filepath.Join(root, "stat")
	writeSysFile(t, stat, "cpu  100 0 100 800 0 0 0 0 0 0\n")

	s := &cpuSensor{}
	if _, err := s.Load(); err != nil { // baseline
		t.Fatal(err)
	}

	time.Sleep(60 * time.Millisecond)
	// baseline total=1000 idle=800; now total=1100 idle=810 →
	// Δtotal=100, Δidle=10 → (100−10)/100 × 100 = 90%.
	writeSysFile(t, stat, "cpu  185 0 105 810 0 0 0 0 0 0\n")

	load, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if load < 89.9 || load > 90.1 {
		t.Fatalf("got %v, want ≈90", load)
	}
}

func TestCpuSensorLoadRapidCallsReturnZero(t *testing.T) {
	root := setupProcRoot(t)
	stat := filepath.Join(root, "stat")
	writeSysFile(t, stat, "cpu  100 0 100 800 0 0 0 0 0 0\n")

	s := &cpuSensor{}
	if _, err := s.Load(); err != nil { // baseline
		t.Fatal(err)
	}

	// Second call right away (no 50 ms gap) must not sample.
	writeSysFile(t, stat, "cpu  190 0 110 810 0 0 0 0 0 0\n")
	load, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if load != 0 {
		t.Fatalf("got %v, want 0 (too soon to sample)", load)
	}
}
