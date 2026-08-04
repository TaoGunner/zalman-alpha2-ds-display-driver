package sensor

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindGpuHwmon(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input"), "45000\n")

	devices, err := findGpuHwmon()
	if err != nil {
		t.Fatal(err)
	}
	want := []gpuHwmonDevice{{
		name:  "amdgpu",
		dir:   filepath.Join(root, "class", "hwmon", "hwmon6"),
		paths: []string{filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input")},
	}}
	if !reflect.DeepEqual(devices, want) {
		t.Fatalf("got %+v, want %+v", devices, want)
	}
}

func TestFindGpuHwmonMultiple(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input"), "45000\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon7", "name"), "nvidia\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon7", "temp1_label"), "gpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon7", "temp1_input"), "60000\n")

	devices, err := findGpuHwmon()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("got %d devices, want 2", len(devices))
	}
	if devices[0].name != "amdgpu" || devices[1].name != "nvidia" {
		t.Fatalf("got %v, want [amdgpu nvidia]", []string{devices[0].name, devices[1].name})
	}
}

func TestFindGpuHwmonPrefersEdge(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input"), "45000\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp2_label"), "junction\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp2_input"), "60000\n")

	devices, err := findGpuHwmon()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input")
	if len(devices) != 1 || devices[0].paths[0] != want {
		t.Fatalf("got %v, want [%s] (edge preferred)", devices, want)
	}
}

func TestFindGpuHwmonNone(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "name"), "k10temp\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_label"), "Tctl\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon4", "temp1_input"), "52000\n")

	if _, err := findGpuHwmon(); err == nil {
		t.Fatal("expected error when no GPU hwmon sensor")
	}
}

func TestNewHwmonSensors(t *testing.T) {
	root := setupSysRoot(t)
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "name"), "amdgpu\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_label"), "edge\n")
	writeSysFile(t, filepath.Join(root, "class", "hwmon", "hwmon6", "temp1_input"), "45000\n")

	sensors, err := newHwmonSensors()
	if err != nil {
		t.Fatal(err)
	}
	if len(sensors) != 1 {
		t.Fatalf("got %d sensors, want 1", len(sensors))
	}
	s := sensors[0]
	if s.Index() != 0 {
		t.Fatalf("index: got %d, want 0", s.Index())
	}
	if name, err := s.Name(); err != nil || name != "amdgpu" {
		t.Fatalf("name: got %q, %v, want amdgpu", name, err)
	}
	temp, err := s.Temperature()
	if err != nil {
		t.Fatal(err)
	}
	if temp != 45 {
		t.Fatalf("temp: got %v, want 45", temp)
	}
}

func TestHwmonGpuSensorTemperatureMax(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "temp1_input")
	p2 := filepath.Join(dir, "temp2_input")
	writeSysFile(t, p1, "45000\n")
	writeSysFile(t, p2, "60000\n")

	s := &hwmonGpuSensor{dir: dir, paths: []string{p1, p2}}
	temp, err := s.Temperature()
	if err != nil {
		t.Fatal(err)
	}
	if temp != 60 {
		t.Fatalf("got %v, want 60 (max)", temp)
	}
}

func TestHwmonGpuSensorTemperatureSkipsFailed(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "temp1_input")
	p2 := filepath.Join(dir, "temp2_input")
	writeSysFile(t, p1, "45000\n")
	writeSysFile(t, p2, "0\n")

	s := &hwmonGpuSensor{dir: dir, paths: []string{p1, p2}}
	temp, err := s.Temperature()
	if err != nil {
		t.Fatal(err)
	}
	if temp != 45 {
		t.Fatalf("got %v, want 45 (invalid source skipped)", temp)
	}
}

func TestHwmonGpuSensorTemperatureError(t *testing.T) {
	dir := t.TempDir()
	s := &hwmonGpuSensor{dir: dir, paths: []string{filepath.Join(dir, "missing_input")}}

	if _, err := s.Temperature(); err == nil {
		t.Fatal("expected error when all sources fail")
	}
}

func TestHwmonGpuSensorFanSpeed(t *testing.T) {
	dir := t.TempDir()
	writeSysFile(t, filepath.Join(dir, "fan1_input"), "1450\n")

	s := &hwmonGpuSensor{dir: dir}
	rpm, pct, err := s.FanSpeed()
	if err != nil {
		t.Fatal(err)
	}
	if rpm != 1450 || pct != 0 {
		t.Fatalf("got rpm=%d pct=%d, want rpm=1450 pct=0", rpm, pct)
	}
}

func TestHwmonGpuSensorFanSpeedNone(t *testing.T) {
	s := &hwmonGpuSensor{dir: t.TempDir()}

	if _, _, err := s.FanSpeed(); err == nil {
		t.Fatal("expected error when fan sensor is missing")
	}
}

func TestHwmonGpuSensorMemoryUnsupported(t *testing.T) {
	s := &hwmonGpuSensor{dir: t.TempDir()}

	if _, _, err := s.Memory(); err == nil {
		t.Fatal("expected error when memory is not available via hwmon")
	}
}
