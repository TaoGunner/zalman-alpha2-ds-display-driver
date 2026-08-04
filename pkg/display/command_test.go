package display

import (
	"testing"
	"time"

	"zalman-alpha2-ds-display-driver/assets"
)

// TestRotationGradient cycles the display through every rotation angle using a
// horizontal red→blue gradient as the background, pausing at each angle so the
// orientation can be verified visually. Requires the display to be connected.
func TestRotationGradient(t *testing.T) {
	if !devicePresent() {
		t.Skip("display not connected")
	}

	d := New()
	if err := d.Handshake(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	if err := d.SetBackground(assets.GradientHRedBlue); err != nil {
		t.Fatal(err)
	}

	for _, r := range []Rotate{Rotate0, Rotate90, Rotate180, Rotate270} {
		if err := d.SetRotation(r); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}

	if err := d.SetRotation(Rotate0); err != nil {
		t.Fatal(err)
	}

	if err := d.SetBackground(assets.Black); err != nil {
		t.Fatal(err)
	}
}

// TestBrightnessSteps displays a gray ramp background and steps the backlight
// brightness through 10, 25, 50, 75 and 100 %, pausing 500 ms at each level.
// Requires the display to be connected.
func TestBrightnessSteps(t *testing.T) {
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

	if err := d.SetBrightness(10); err != nil {
		t.Fatal(err)
	}

	if err := d.SetBackground(assets.GraySteps); err != nil {
		t.Fatal(err)
	}

	for _, level := range []uint8{10, 25, 50, 75, 100} {
		if err := d.SetBrightness(level); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}
