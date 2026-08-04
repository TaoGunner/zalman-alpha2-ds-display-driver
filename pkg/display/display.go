package display

import (
	"errors"
	"sync"
	"time"

	"github.com/google/gousb"
)

const (
	// Display USB VID:PID (HWCX-TECH, STM32 CDC ACM).
	vid = 0x0483
	pid = 0x5740

	// Bulk endpoint OUT 0x02 (host→device). The protocol is write-only; the
	// IN endpoint 0x82 is not used.
	bulkOutEP = 0x02
)

// Rotate is the image rotation code (CMD 08).
type Rotate uint8

const (
	Rotate0   Rotate = 0 // 0°
	Rotate90  Rotate = 1 // 90°
	Rotate180 Rotate = 2 // 180°
	Rotate270 Rotate = 3 // 270°
)

// Theme is a set of JPEG frames for flash upload (host-less autoloop).
type Theme struct {
	FPS    uint32
	Frames [][]byte
}

// Display is the HWCX-TECH 320x320 USB display driver interface.
type Display interface {
	// Lifecycle.
	Handshake() error
	Close() error

	// Background layer (JPEG).
	SetBackground(jpeg []byte) error
	SetTheme(theme *Theme) error
	StartStream() error
	StreamFrame(jpeg []byte) error
	StopStream() error

	// Overlay layer (RLE).
	SetOverlay(rle []byte) error
	UpdateOverlay(rle []byte) error
	ClearOverlay() error

	// Commands.
	SetBrightness(level uint8) error
	SetRotation(r Rotate) error
	StartKeepAlive(interval time.Duration) (stop func(), done <-chan error)
}

// usbDisplay implements Display over USB (libusb/gousb).
type usbDisplay struct {
	mu           sync.Mutex
	ctx          *gousb.Context
	dev          *gousb.Device
	cfg          *gousb.Config
	intf         *gousb.Interface // data interface (1)
	out          *gousb.OutEndpoint
	brightness   uint8 // last level from SetBrightness, re-asserted by keepalive
	isHandshaked bool
	isStreaming  bool
	isClosed     bool
}

// ready checks that the connection is established and the handshake was
// performed. Must be called with mu held.
func (d *usbDisplay) ready() error {
	switch {
	case d.isClosed:
		return errors.New("display closed")
	case !d.isHandshaked:
		return errors.New("handshake not performed")
	case d.out == nil:
		return errors.New("display not initialized")
	}
	return nil
}

// New returns a Display in the disconnected state; call Handshake to open
// the USB connection.
func New() Display {
	return &usbDisplay{brightness: maxBrightness}
}
