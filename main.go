// Command zalman-alpha2-ds is the Linux driver for the HWCX-TECH 320x320 USB
// display (Zalman Alpha 2 DS): it connects to the display, keeps the backlight
// alive, and periodically redraws the overlay layer with system data.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"zalman-alpha2-ds-display-driver/assets"
	"zalman-alpha2-ds-display-driver/pkg/display"
	"zalman-alpha2-ds-display-driver/pkg/sensor"
	"zalman-alpha2-ds-display-driver/pkg/status"
)

func main() {
	var (
		interval   = flag.Duration("interval", time.Second, "overlay update interval")
		brightness = flag.Uint("brightness", 100, "brightness level (0-100)")
		rotation   = flag.Uint("rotation", 0, "rotation in degrees (0, 90, 180, 270)")
	)
	flag.Parse()

	rot, err := parseRotation(*rotation)
	if err != nil {
		slog.Error("flags", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Sensors do not depend on the display: initialize once, reuse across
	// reconnects. Missing sensors degrade gracefully (rows are skipped).
	cpu, err := sensor.NewCpuSensor()
	if err != nil {
		slog.Warn("sensor", "cpu", err)
		cpu = nil
	}
	gpus, err := sensor.NewGpuSensors()
	if err != nil {
		slog.Warn("sensor", "gpu", err)
		gpus = nil
	}
	defer sensor.CloseAll(gpus)
	mem := sensor.NewMemSensor()
	disk := sensor.NewDiskSensor("/")

	if cpu != nil {
		if name, err := cpu.Name(); err == nil {
			slog.Info("sensor", "cpu", name)
		}
	}
	for _, g := range gpus {
		if name, err := g.Name(); err == nil {
			slog.Info("sensor", "gpu", g.Index(), "name", name)
		}
	}

	backoff := time.Second
	maxBackoff := 30 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}

		d := display.New()
		if err := connect(d, uint8(*brightness), rot); err != nil {
			slog.Error("connect", "err", err)
			time.Sleep(backoff)
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = time.Second

		err := run(ctx, d, *interval, cpu, gpus, mem, disk)
		_ = d.Close()
		if err != nil && ctx.Err() == nil {
			slog.Error("run", "err", err)
			slog.Info("device disconnected, waiting")
		}
	}
}

// parseRotation converts degrees to the display rotation code.
func parseRotation(deg uint) (display.Rotate, error) {
	switch deg {
	case 0:
		return display.Rotate0, nil
	case 90:
		return display.Rotate90, nil
	case 180:
		return display.Rotate180, nil
	case 270:
		return display.Rotate270, nil
	default:
		return 0, fmt.Errorf("invalid rotation %d°, want one of 0, 90, 180, 270", deg)
	}
}

// connect performs the handshake and prepares the display: brightness,
// rotation, and a black background for the overlay layer.
func connect(d display.Display, brightness uint8, rot display.Rotate) error {
	if err := d.Handshake(); err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	if err := d.SetBrightness(brightness); err != nil {
		return fmt.Errorf("brightness: %w", err)
	}
	if err := d.SetRotation(rot); err != nil {
		return fmt.Errorf("rotation: %w", err)
	}
	if err := d.SetBackground(assets.Black); err != nil {
		return fmt.Errorf("background: %w", err)
	}
	return nil
}

// run keeps the display alive and redraws the overlay every interval until
// the context is cancelled or the connection fails.
func run(ctx context.Context, d display.Display, interval time.Duration,
	cpu sensor.CpuSensor, gpus []sensor.GpuSensor, mem sensor.MemSensor, disk sensor.DiskSensor) error {
	stop, done := d.StartKeepAlive(500 * time.Millisecond)
	drained := false
	defer func() {
		stop()
		if !drained {
			<-done // drain once so the keepalive goroutine never leaks
		}
	}()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// First frame immediately — the first CPU Load() call only stores a
	// baseline and returns 0.
	if err := render(d, cpu, gpus, mem, disk); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			drained = true
			if err != nil {
				return fmt.Errorf("keepalive: %w", err)
			}
			return nil
		case <-ticker.C:
			if err := render(d, cpu, gpus, mem, disk); err != nil {
				return err
			}
		}
	}
}

// render reads all sensors into a status.Snapshot, draws it onto the canvas
// and sends the overlay frame. Rows whose sensor is missing are skipped.
func render(d display.Display, cpu sensor.CpuSensor, gpus []sensor.GpuSensor,
	mem sensor.MemSensor, disk sensor.DiskSensor) error {
	var snap status.Snapshot
	if cpu != nil {
		snap.HasCPU = true
		snap.CPUName, _ = cpu.Name()
		snap.CPUTemp, _ = cpu.Temperature()
		snap.CPULoad, _ = cpu.Load()
	}
	if mem != nil {
		if t, err := mem.Total(); err == nil {
			if u, err := mem.Used(); err == nil {
				snap.RAMTotal, snap.RAMUsed = t, u
				snap.HasRAM = true
			}
		}
	}
	if disk != nil {
		if t, err := disk.Total(); err == nil {
			if u, err := disk.Used(); err == nil {
				snap.DiskTotal, snap.DiskUsed = t, u
				snap.HasDisk = true
			}
		}
	}
	for _, g := range gpus {
		gpu := status.Gpu{Temp: mustTemp(g)}
		if n, err := g.Name(); err == nil {
			gpu.Name = n
		}
		if rpm, pct, err := g.FanSpeed(); err == nil {
			gpu.FanRPM, gpu.FanPct, gpu.HasFan = rpm, pct, true
		}
		if used, total, err := g.Memory(); err == nil {
			gpu.MemUsed, gpu.MemTotal, gpu.HasMem = used, total, true
		}
		snap.GPUs = append(snap.GPUs, gpu)
	}
	return d.SetOverlay(status.Render(snap))
}

// mustTemp reads a GPU temperature, returning 0 when unavailable.
func mustTemp(g sensor.GpuSensor) float64 {
	temp, _ := g.Temperature()
	return temp
}
