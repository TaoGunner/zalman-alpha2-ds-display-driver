package display

import (
	"context"
	"errors"
	"time"
)

const (
	// Backlight brightness range (CMD 08). The display becomes unreadable
	// below 10; the official software never exceeds 100.
	minBrightness = 10
	maxBrightness = 100
)

// clampBrightness clamps a brightness level into [minBrightness, maxBrightness].
func clampBrightness(level uint8) uint8 {
	if level < minBrightness {
		return minBrightness
	}
	if level > maxBrightness {
		return maxBrightness
	}
	return level
}

// SetBrightness sets the backlight brightness (CMD 08, brightness field).
// The level is clamped to 10–100 and stored; the keepalive and background
// re-assertions reuse it so a user-set level survives the next command.
func (d *usbDisplay) SetBrightness(level uint8) error {
	level = clampBrightness(level)

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	d.brightness = level
	// P1=0xFF (keep rotation), P2=level.
	return d.writeCMD([]byte{0x08, 0xFF, level})
}

// SetRotation rotates the image without redrawing (CMD 08, rotation field).
func (d *usbDisplay) SetRotation(r Rotate) error {
	if r > Rotate270 {
		return errors.New("SetRotation: invalid rotation")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	// P1=rotation, P2=0xFF (keep brightness).
	return d.writeCMD([]byte{0x08, byte(r), 0xFF})
}

// StartKeepAlive runs a goroutine that re-sends the full-brightness command
// every interval, because the display switches its backlight off ~1 s after
// the last command.
//
// stop() ends the goroutine (done receives nil). done receives an error if a
// write fails or the display is closed while the goroutine is running.
func (d *usbDisplay) StartKeepAlive(interval time.Duration) (stop func(), done <-chan error) {
	if interval <= 0 {
		ch := make(chan error, 1)
		ch <- errors.New("StartKeepAlive: interval must be positive")
		close(ch)
		return func() {}, ch
	}

	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				ch <- nil
				return
			case <-ticker.C:
				d.mu.Lock()
				err := d.ready()
				if err == nil {
					err = d.writeCMD([]byte{0x08, 0xFF, d.brightness})
				}
				d.mu.Unlock()
				if err != nil {
					ch <- err
					return
				}
			}
		}
	}()
	return cancel, ch
}
