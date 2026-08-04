package sensor

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/NVIDIA/go-nvml/pkg/nvml"
)

// nvmlRefCount is the NVML reference counter. Init is called by the first
// NewGpuSensors, Shutdown by the last CloseAll. Protects against refcount
// drift when sensors are created and closed repeatedly (hot-plug reconnect).
var nvmlRefCount int32

// GpuSensor reads parameters of a single GPU.
type GpuSensor interface {
	// Index returns the ordinal GPU number (0-based).
	Index() int

	// Name returns the GPU name (e.g. "NVIDIA GeForce RTX 3090").
	Name() (string, error)

	// Temperature returns the GPU core temperature in °C.
	Temperature() (float64, error)

	// FanSpeed returns the fan speed in RPM and percent (0–100).
	// If no RPM sensor is available, rpm is 0.
	FanSpeed() (rpm uint32, pct uint32, err error)

	// Memory returns the used and total GPU memory in bytes.
	Memory() (used uint64, total uint64, err error)

	// Close releases the sensor. NVML Shutdown happens in CloseAll.
	Close()
}

// NewGpuSensors returns sensors for all GPUs. NVIDIA GPUs are read through
// NVML (full data: name, temperature, fan, memory). If NVML is unavailable or
// no NVIDIA GPU is found, it falls back to hwmon temperature sensors
// (amdgpu/nvidia/nouveau/radeon), which expose temperature only.
func NewGpuSensors() ([]GpuSensor, error) {
	if sensors, err := newNvmlSensors(); err == nil && len(sensors) > 0 {
		return sensors, nil
	}
	return newHwmonSensors()
}

// newNvmlSensors creates sensors for all NVIDIA GPUs via NVML.
// Calls nvml.Init() with refcount protection.
func newNvmlSensors() ([]GpuSensor, error) {
	if atomic.AddInt32(&nvmlRefCount, 1) == 1 {
		if ret := nvml.Init(); ret != nvml.SUCCESS {
			atomic.AddInt32(&nvmlRefCount, -1)
			return nil, fmt.Errorf("nvml init: %v", nvml.ErrorString(ret))
		}
	}

	count, ret := nvml.DeviceGetCount()
	if ret != nvml.SUCCESS {
		shutdownNVML()
		return nil, fmt.Errorf("nvml device count: %v", nvml.ErrorString(ret))
	}

	var sensors []GpuSensor
	for i := 0; i < count; i++ {
		device, ret := nvml.DeviceGetHandleByIndex(i)
		if ret != nvml.SUCCESS {
			continue
		}
		sensors = append(sensors, &nvmlGpuSensor{device: device, index: i})
	}

	if len(sensors) == 0 {
		shutdownNVML()
		return nil, errors.New("no NVIDIA GPUs found")
	}

	return sensors, nil
}

// nvmlGpuSensor is backed by an NVML device handle.
type nvmlGpuSensor struct {
	device nvml.Device
	index  int
}

func (s *nvmlGpuSensor) Index() int { return s.index }

func (s *nvmlGpuSensor) Name() (string, error) {
	name, ret := nvml.DeviceGetName(s.device)
	if ret != nvml.SUCCESS {
		return "", fmt.Errorf("nvml name: %v", nvml.ErrorString(ret))
	}
	return name, nil
}

func (s *nvmlGpuSensor) Temperature() (float64, error) {
	temp, ret := nvml.DeviceGetTemperature(s.device, nvml.TEMPERATURE_GPU)
	if ret != nvml.SUCCESS {
		return 0, fmt.Errorf("nvml temperature: %v", nvml.ErrorString(ret))
	}
	return float64(temp), nil
}

// FanSpeed tries RPM via DeviceGetFanSpeedRPM, then percent via
// DeviceGetFanSpeed. If RPM is unavailable it returns only the percent.
func (s *nvmlGpuSensor) FanSpeed() (rpm uint32, pct uint32, err error) {
	info, ret := nvml.DeviceGetFanSpeedRPM(s.device)
	if ret == nvml.SUCCESS {
		rpm = info.Speed
	}
	pct, ret2 := nvml.DeviceGetFanSpeed(s.device)
	if ret2 != nvml.SUCCESS {
		if rpm > 0 {
			return rpm, 0, nil
		}
		return 0, 0, fmt.Errorf("nvml fan speed: %v", nvml.ErrorString(ret2))
	}
	return rpm, pct, nil
}

// Memory makes one DeviceGetMemoryInfo call and returns used+total.
func (s *nvmlGpuSensor) Memory() (used uint64, total uint64, err error) {
	mem, ret := nvml.DeviceGetMemoryInfo(s.device)
	if ret != nvml.SUCCESS {
		return 0, 0, fmt.Errorf("nvml memory: %v", nvml.ErrorString(ret))
	}
	return mem.Used, mem.Total, nil
}

func (s *nvmlGpuSensor) Close() {}

// newHwmonSensors creates sensors from sysfs hwmon GPU temperature sources.
func newHwmonSensors() ([]GpuSensor, error) {
	devices, err := findGpuHwmon()
	if err != nil {
		return nil, err
	}
	var sensors []GpuSensor
	for _, d := range devices {
		sensors = append(sensors, &hwmonGpuSensor{
			index: len(sensors),
			name:  d.name,
			dir:   d.dir,
			paths: d.paths,
		})
	}
	if len(sensors) == 0 {
		return nil, errors.New("no GPU hwmon sensor found")
	}
	return sensors, nil
}

// hwmonGpuSensor is backed by sysfs hwmon files; it exposes temperature only.
type hwmonGpuSensor struct {
	index int
	name  string
	dir   string
	paths []string
}

func (s *hwmonGpuSensor) Index() int { return s.index }

func (s *hwmonGpuSensor) Name() (string, error) {
	return s.name, nil
}

func (s *hwmonGpuSensor) Temperature() (float64, error) {
	max := math.Inf(-1)
	for _, p := range s.paths {
		temp, err := readTemp(p)
		if err != nil {
			continue
		}
		max = math.Max(max, temp)
	}
	if math.IsInf(max, -1) {
		return 0, errors.New("failed to read GPU temperature")
	}
	return max, nil
}

func (s *hwmonGpuSensor) FanSpeed() (rpm uint32, pct uint32, err error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "fan1_input"))
	if err != nil {
		return 0, 0, fmt.Errorf("hwmon fan: %w", err)
	}
	var v uint32
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &v); err != nil {
		return 0, 0, fmt.Errorf("hwmon fan: %w", err)
	}
	return v, 0, nil
}

func (s *hwmonGpuSensor) Memory() (used uint64, total uint64, err error) {
	return 0, 0, errors.New("GPU memory is not available via hwmon")
}

func (s *hwmonGpuSensor) Close() {}

// gpuHwmonDevice is one GPU temperature source found in sysfs hwmon.
type gpuHwmonDevice struct {
	name  string
	dir   string
	paths []string
}

var gpuDrivers = map[string]bool{
	"amdgpu":  true,
	"nvidia":  true,
	"nouveau": true,
	"radeon":  true,
}

var gpuLabels = []string{"edge", "junction"}

// findGpuHwmon scans sysfs hwmon/ for known GPU drivers and best temp labels.
func findGpuHwmon() ([]gpuHwmonDevice, error) {
	dirs, err := filepath.Glob(filepath.Join(sysRoot, "class", "hwmon", "hwmon*"))
	if err != nil {
		return nil, fmt.Errorf("glob hwmon: %w", err)
	}
	var devices []gpuHwmonDevice
	for _, dir := range dirs {
		nameData, err := os.ReadFile(filepath.Join(dir, "name"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(nameData))
		if !gpuDrivers[name] {
			continue
		}
		if p := findBestTempByLabels(dir, gpuLabels); p != "" {
			devices = append(devices, gpuHwmonDevice{name: name, dir: dir, paths: []string{p}})
		}
	}
	if len(devices) == 0 {
		return nil, errors.New("no GPU hwmon sensor found")
	}
	return devices, nil
}

// CloseAll closes all sensors and calls nvml.Shutdown() on the last reference
// (refcount → 0).
func CloseAll(sensors []GpuSensor) {
	for _, s := range sensors {
		s.Close()
	}
	shutdownNVML()
}

func shutdownNVML() {
	for {
		cur := atomic.LoadInt32(&nvmlRefCount)
		if cur <= 0 {
			return
		}
		if atomic.CompareAndSwapInt32(&nvmlRefCount, cur, cur-1) {
			if cur == 1 {
				_ = nvml.Shutdown()
			}
			return
		}
	}
}
