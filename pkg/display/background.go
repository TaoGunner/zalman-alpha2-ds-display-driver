package display

import (
	"context"
	"encoding/binary"
	"errors"
	"time"
)

const (
	// Number of RLE clears the official software sends before each JPEG load.
	rleClearCount = 4
)

// SetBackground loads a static JPEG image (CMD 02, mode 0x01) as the
// background layer. Sequence: 4× RLE clear → 02 18 00 01 → 05 [len LE] →
// JPEG → 0x00 terminator → 06 commit.
func (d *usbDisplay) SetBackground(jpeg []byte) error {
	if len(jpeg) == 0 {
		return errors.New("SetBackground: empty JPEG")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	for range rleClearCount {
		if err := d.sendRleClear(); err != nil {
			return err
		}
	}
	if err := d.writeCMD([]byte{0x02, 0x18, 0x00, 0x01}); err != nil {
		return err
	}
	if err := d.writeSize(len(jpeg)); err != nil {
		return err
	}
	if _, err := d.write(jpeg); err != nil {
		return err
	}
	if _, err := d.write([]byte{0x00}); err != nil {
		return err
	}
	if err := d.writeCMD([]byte{0x06, 0, 0, 0}); err != nil {
		return err
	}
	// The backlight turns off ~1 s after the last command; re-assert it at
	// full brightness right after the commit.
	return d.writeCMD([]byte{0x08, 0xFF, maxBrightness})
}

// SetTheme flashes all theme frames into the display flash (CMD 02 mode
// fps/count). The display then loops them at FPS without the host. Each frame
// body is the JPEG padded with zeros to a multiple of 64 bytes, while CMD 05
// carries the exact JPEG length (refs/alpha2ds/doc/DEVICE.md §5.3).
func (d *usbDisplay) SetTheme(theme *Theme) error {
	if theme == nil || len(theme.Frames) == 0 {
		return errors.New("SetTheme: empty theme")
	}
	if theme.FPS == 0 {
		return errors.New("SetTheme: zero FPS")
	}
	if len(theme.Frames) > 0xFFFF {
		return errors.New("SetTheme: too many frames")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	cmd := []byte{0x02, byte(theme.FPS), byte(len(theme.Frames) >> 8), byte(len(theme.Frames))}
	if err := d.writeCMD(cmd); err != nil {
		return err
	}

	// The backlight would switch off ~1 s into the upload, so weave a
	// brightness keep-alive in while flashing.
	lastKeepAlive := time.Now()
	for _, f := range theme.Frames {
		if time.Since(lastKeepAlive) >= time.Second {
			if err := d.writeCMD([]byte{0x08, 0xFF, maxBrightness}); err != nil {
				return err
			}
			lastKeepAlive = time.Now()
		}
		if err := d.writeSize(len(f)); err != nil {
			return err
		}
		if _, err := d.write(f); err != nil {
			return err
		}
		if pad := len(f) % 64; pad != 0 {
			if _, err := d.write(make([]byte, 64-pad)); err != nil {
				return err
			}
		}
	}
	if err := d.writeCMD([]byte{0x06, 0, 0, 0}); err != nil {
		return err
	}
	return d.writeCMD([]byte{0x08, 0xFF, maxBrightness})
}

// StartStream enters live-stream mode (CMD 02, mode 0xF1). Frames are pushed
// by the host with StreamFrame; no flash memory is used.
func (d *usbDisplay) StartStream() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	if d.isStreaming {
		return errors.New("stream already started")
	}
	if err := d.writeCMD([]byte{0x02, 0x18, 0x00, 0xF1}); err != nil {
		return err
	}
	d.isStreaming = true
	return nil
}

// StreamFrame sends one JPEG frame in live-stream mode.
func (d *usbDisplay) StreamFrame(jpeg []byte) error {
	if len(jpeg) == 0 {
		return errors.New("StreamFrame: empty JPEG")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	if !d.isStreaming {
		return errors.New("stream not started")
	}
	if err := d.writeSize(len(jpeg)); err != nil {
		return err
	}
	_, err := d.out.Write(jpeg)
	return err
}

// StopStream commits and exits live-stream mode (CMD 06).
func (d *usbDisplay) StopStream() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.ready(); err != nil {
		return err
	}
	if !d.isStreaming {
		return errors.New("stream not started")
	}
	if err := d.writeCMD([]byte{0x06, 0, 0, 0}); err != nil {
		return err
	}
	d.isStreaming = false
	return nil
}

// sendRleClear sends one RLE clear frame (fill 102400 transparent pixels).
// Must be called with mu held.
func (d *usbDisplay) sendRleClear() error {
	if _, err := d.write(make([]byte, 16)); err != nil {
		return err
	}
	// Header: layer 03, RLE length 12, 320×320.
	if _, err := d.write([]byte{
		0x07, 0x03, 0x00, 0x00, 0x0C, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x40, 0x01, 0x40, 0x01,
	}); err != nil {
		return err
	}
	// RLE: fill 102400 (0x019000) transparent pixels + terminator.
	if _, err := d.write([]byte{
		0x00, 0x90, 0x01, 0x02, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}); err != nil {
		return err
	}
	_, err := d.write([]byte{0x00})
	return err
}

// writeTimeout bounds each bulk write so a device stuck mid-transfer returns
// an error instead of blocking forever.
const writeTimeout = 5 * time.Second

// write sends b over the bulk OUT endpoint within writeTimeout. Must be called
// with mu held.
func (d *usbDisplay) write(b []byte) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return d.out.WriteContext(ctx, b)
}

// writeCMD writes a command as a 16-byte block: opcode + params, zero-padded.
// Must be called with mu held.
func (d *usbDisplay) writeCMD(first []byte) error {
	msg := make([]byte, 16)
	copy(msg, first)
	_, err := d.write(msg)
	return err
}

// writeSize writes CMD 05 with the JPEG size (u32 little-endian).
// Must be called with mu held.
func (d *usbDisplay) writeSize(n int) error {
	msg := make([]byte, 16)
	msg[0] = 0x05
	binary.LittleEndian.PutUint32(msg[4:8], uint32(n))
	_, err := d.write(msg)
	return err
}
