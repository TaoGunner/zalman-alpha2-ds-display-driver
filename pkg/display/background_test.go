package display

import (
	"testing"
	"time"

	"github.com/google/gousb"

	"zalman-alpha2-ds-display-driver/assets"
)

// devicePresent reports whether the display is connected, so live tests can
// skip when it is absent.
func devicePresent() bool {
	ctx := gousb.NewContext()
	defer func() { _ = ctx.Close() }()
	devs, err := ctx.OpenDevices(func(desc *gousb.DeviceDesc) bool {
		return desc.Vendor == gousb.ID(vid) && desc.Product == gousb.ID(pid)
	})
	if err != nil {
		return false
	}
	for _, d := range devs {
		_ = d.Close()
	}
	return len(devs) > 0
}

// TestBackgroundColorbars loads the colorbars JPEG as the background layer and
// keeps the image visible for a few seconds. Requires the display to be
// connected.
func TestBackgroundColorbars(t *testing.T) {
	if !devicePresent() {
		t.Skip("display not connected")
	}

	d := New()
	if err := d.Handshake(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	// Rotation persists in the display until power cycle; force a known state.
	if err := d.SetRotation(Rotate0); err != nil {
		t.Fatal(err)
	}

	if err := d.SetBackground(assets.Colorbars); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)

	if err := d.SetBackground(assets.Checker8); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
}
