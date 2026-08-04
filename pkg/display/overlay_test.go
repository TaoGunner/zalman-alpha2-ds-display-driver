package display

import (
	"testing"
	"time"

	"zalman-alpha2-ds-display-driver/assets"
	"zalman-alpha2-ds-display-driver/pkg/canvas"
)

// TestOverlayElements draws several primitives plus text and 2x-scaled text
// on a canvas, encodes it to RLE and uploads it as the overlay layer.
// Requires the display to be connected.
func TestOverlayElements(t *testing.T) {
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

	// Dark background so the overlay elements stand out.
	if err := d.SetBackground(assets.Black); err != nil {
		t.Fatal(err)
	}

	c := canvas.New(320, 320)
	c.DrawRect(8, 8, 60, 60, canvas.RGB(255, 0, 0))
	c.FillRect(84, 8, 60, 60, canvas.RGB(0, 0, 255))
	c.DrawLine(8, 84, 144, 160, canvas.RGB(0, 255, 0))
	c.DrawCircle(100, 200, 40, canvas.RGB(0, 255, 255))
	c.FillCircle(220, 200, 40, canvas.RGB(255, 165, 0))
	c.FillTriangle(160, 16, 240, 96, 160, 96, canvas.RGB(255, 0, 255))
	c.DrawText(8, 240, 1, "HELLO 320", canvas.RGB(255, 255, 255))
	c.DrawText(8, 268, 2, "WORLD x2", canvas.RGB(255, 255, 0))

	if err := d.SetOverlay(c.EncodeRLE()); err != nil {
		t.Fatal(err)
	}

	stop, done := d.StartKeepAlive(500 * time.Millisecond)
	time.Sleep(3 * time.Second)
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// Clear the overlay so it does not linger over the next test's image.
	if err := d.ClearOverlay(); err != nil {
		t.Fatal(err)
	}
}
