package display

import (
	"testing"
	"time"

	"zalman-alpha2-ds-display-driver/assets"
	"zalman-alpha2-ds-display-driver/pkg/theme"
)

// TestLoadTheme flashes the embedded cat.th theme into the display flash and
// leaves it looping. The display runs the animation without the host.
// Requires the display to be connected.
func TestLoadTheme(t *testing.T) {
	if !devicePresent() {
		t.Skip("display not connected")
	}
	fps, frames, err := theme.Parse(assets.CatTheme)
	if err != nil {
		t.Fatal(err)
	}

	d := New()
	if err := d.Handshake(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	// Rotation is persistent across uploads, so set the natural orientation
	// first in case the display was left in another state.
	if err := d.SetRotation(Rotate0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetTheme(&Theme{FPS: uint32(fps), Frames: frames}); err != nil {
		t.Fatal(err)
	}

	// The display loops the flashed animation on its own, but its backlight
	// still turns off ~1 s after the last command, so keep the connection
	// alive while it plays (refs/alpha2ds/doc/DEVICE.md §3.4, §7.3).
	stop, done := d.StartKeepAlive(500 * time.Millisecond)
	time.Sleep(3 * time.Second)
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
