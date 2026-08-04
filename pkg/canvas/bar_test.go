package canvas

import "testing"

func TestHeatColor(t *testing.T) {
	cases := []struct {
		pct          float64
		wantR, wantG uint8
	}{
		{0, 0, 255},
		{25, 127, 255},
		{50, 255, 255},
		{75, 255, 127},
		{100, 255, 0},
	}
	for _, c := range cases {
		col := HeatColor(c.pct)
		if col.R != c.wantR || col.G != c.wantG || col.B != 0 || col.A != 255 {
			t.Errorf("HeatColor(%v) = %+v, want (%d,%d,0,255)", c.pct, col, c.wantR, c.wantG)
		}
	}
}

func TestHeatColorClamps(t *testing.T) {
	for _, p := range []float64{-10, 150, 500} {
		col := HeatColor(p)
		if col.A != 255 {
			t.Fatalf("HeatColor(%v) alpha = %d, want 255", p, col.A)
		}
	}
}

func TestDrawBar(t *testing.T) {
	c := New(200, 60)
	// Bar 100 wide, h 30, pct=50 → fill = (100−4)/2 = 48 px.
	c.DrawBar(10, 10, 100, 30, 50, HeatColor(50), "")

	// Border (2px white).
	if px := c.Image().RGBAAt(10, 10); px.R != 255 || px.G != 255 || px.B != 255 {
		t.Fatalf("border top-left = %v, want white", px)
	}
	// Filled area (yellow).
	if px := c.Image().RGBAAt(15, 25); px.R != 255 || px.G != 255 || px.B != 0 {
		t.Fatalf("filled px = %v, want yellow", px)
	}
	// Inner area beyond the fill (dark gray 48).
	if px := c.Image().RGBAAt(95, 25); px.R != 48 || px.G != 48 || px.B != 48 {
		t.Fatalf("unfilled px = %v, want dark gray", px)
	}
	// Outside the bar stays transparent.
	if px := c.Image().RGBAAt(5, 25); px.A != 0 {
		t.Fatalf("outside bar = %v, want transparent", px)
	}
}

func TestDrawBarFullFill(t *testing.T) {
	c := New(60, 30)
	c.DrawBar(5, 5, 40, 20, 100, HeatColor(100), "")
	if px := c.Image().RGBAAt(42, 12); px.R != 255 || px.G != 0 || px.B != 0 {
		t.Fatalf("full fill px = %v, want red", px)
	}
}

func TestDrawTextOutlineAddsPixels(t *testing.T) {
	plain := New(60, 40)
	plain.DrawText(10, 10, 1, "A", RGB(255, 255, 255))

	outlined := New(60, 40)
	outlined.DrawTextOutline(10, 10, 1, "A", RGB(255, 255, 255), RGB(0, 0, 0))

	plainN := countOpaque(plain)
	outlinedN := countOpaque(outlined)
	if outlinedN <= plainN {
		t.Fatalf("outline adds no pixels: plain=%d outlined=%d", plainN, outlinedN)
	}
	// The glyph itself must still be white somewhere.
	white := false
	for i := 0; i < len(outlined.Image().Pix); i += 4 {
		p := outlined.Image().Pix[i : i+4]
		if p[0] == 255 && p[1] == 255 && p[2] == 255 && p[3] == 255 {
			white = true
			break
		}
	}
	if !white {
		t.Fatal("no white text pixel found")
	}
}

func countOpaque(c *Canvas) int {
	n := 0
	for i := 0; i < len(c.Image().Pix); i += 4 {
		if c.Image().Pix[i+3] != 0 {
			n++
		}
	}
	return n
}
