package status

import (
	"testing"

	"zalman-alpha2-ds-display-driver/pkg/canvas"
)

func TestRowsFor(t *testing.T) {
	s := Snapshot{
		HasCPU: true, CPUTemp: 60, CPULoad: 40,
		HasRAM: true, RAMUsed: 8 << 30, RAMTotal: 16 << 30,
		HasDisk: true, DiskUsed: 200_000_000_000, DiskTotal: 1_000_000_000_000,
		GPUs: []Gpu{{Temp: 45, FanRPM: 1200, FanPct: 40, MemUsed: 12 << 30, MemTotal: 24 << 30, HasFan: true, HasMem: true}},
	}
	rows := rowsFor(s)
	want := []string{"CPU TEMP", "CPU LOAD", "RAM", "DISK", "GPU TEMP", "GPU FAN", "GPU MEM"}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, w := range want {
		if rows[i].label != w {
			t.Fatalf("row %d: got %q, want %q", i, rows[i].label, w)
		}
	}
}

func TestRowsForHwmonGpu(t *testing.T) {
	s := Snapshot{
		HasCPU: true, HasRAM: true, RAMTotal: 1 << 30,
		HasDisk: true, DiskTotal: 1 << 30,
		GPUs: []Gpu{{Temp: 45}},
	}
	rows := rowsFor(s)
	if len(rows) != 5 {
		t.Fatalf("got %d rows, want 5 (hwmon GPU: temperature only)", len(rows))
	}
	if rows[4].label != "GPU TEMP" {
		t.Fatalf("last row %q, want GPU TEMP", rows[4].label)
	}
}

func TestRowsForMultipleGpus(t *testing.T) {
	s := Snapshot{GPUs: []Gpu{{Temp: 1, HasFan: true, HasMem: true, MemTotal: 1 << 30}, {Temp: 2}}}
	rows := rowsFor(s)
	want := []string{"GPU0 TEMP", "GPU0 FAN", "GPU0 MEM", "GPU1 TEMP"}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, w := range want {
		if rows[i].label != w {
			t.Fatalf("row %d: got %q, want %q", i, rows[i].label, w)
		}
	}
}

func TestRowsForEmpty(t *testing.T) {
	if rows := rowsFor(Snapshot{}); len(rows) != 0 {
		t.Fatalf("got %d rows, want 0", len(rows))
	}
}

func TestBarPct(t *testing.T) {
	cases := []struct {
		min, max, cur, want float64
	}{
		{30, 90, 30, 0},
		{30, 90, 60, 50},
		{30, 90, 90, 100},
		{0, 100, 150, 100}, // clamped
		{0, 100, -5, 0},    // clamped
		{50, 50, 50, 0},    // degenerate scale
	}
	for _, c := range cases {
		if got := barPct(c.min, c.max, c.cur); got != c.want {
			t.Errorf("barPct(%v,%v,%v) = %v, want %v", c.min, c.max, c.cur, got, c.want)
		}
	}
}

func TestFanLabel(t *testing.T) {
	if got := fanLabel(1200, 40); got != "1200 RPM" {
		t.Fatalf("got %q, want 1200 RPM", got)
	}
	if got := fanLabel(0, 35); got != "35%" {
		t.Fatalf("got %q, want 35%%", got)
	}
}

func TestClipName(t *testing.T) {
	if got := clipName("short"); got != "short" {
		t.Fatalf("got %q, want short", got)
	}
	long := ""
	for len(long) < 60 {
		long += "x"
	}
	got := clipName(long)
	if len(got) != 44 || got[41:] != "..." {
		t.Fatalf("got %q (len %d), want 44 chars ending in ...", got, len(got))
	}
}

func TestNamesTop(t *testing.T) {
	s := Snapshot{
		CPUName: "AMD Ryzen 9 9950X3D",
		GPUs:    []Gpu{{Name: "NVIDIA GeForce RTX 3090"}, {Name: "AMD Radeon"}},
	}
	c := buildCanvas(s)

	// Each name line contains at least one gray pixel on a black background.
	for _, y := range []int{2, 18, 34} {
		found := false
		for dy := 0; dy < 14; dy++ {
			for dx := 0; dx < 300; dx++ {
				px := c.Image().RGBAAt(10+dx, y+dy)
				if px.R == 128 && px.G == 128 && px.B == 128 {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("name line starting at y=%d: no gray pixels found", y)
		}
	}
	// The names pushed the first bar down below the three name lines.
	if px := c.Image().RGBAAt(10, 54); px.A != 0 {
		t.Errorf("pixel above first bar should be empty, got %v", px)
	}
}

func TestLayoutFits(t *testing.T) {
	// Worst case: two full GPUs plus CPU/RAM/DISK must not panic or overflow.
	s := Snapshot{
		HasCPU: true, CPUTemp: 50, CPULoad: 50,
		HasRAM: true, RAMUsed: 1 << 30, RAMTotal: 2 << 30,
		HasDisk: true, DiskUsed: 1 << 30, DiskTotal: 2 << 30,
		GPUs: []Gpu{
			{Name: "A", Temp: 50, HasFan: true, HasMem: true, MemUsed: 1 << 30, MemTotal: 2 << 30},
			{Name: "B", Temp: 50, HasFan: true, HasMem: true, MemUsed: 1 << 30, MemTotal: 2 << 30},
		},
	}
	c := buildCanvas(s) // must not panic
	if len(Render(s)) == 0 {
		t.Fatal("empty RLE")
	}
	// Rows that do not fit are dropped, so nothing renders below 320.
	for y := 300; y < height; y++ {
		for x := 0; x < width; x++ {
			if px := c.Image().RGBAAt(x, y); px.A != 0 {
				t.Fatalf("overflow at (%d,%d): %v", x, y, px)
			}
		}
	}
}

func TestRenderTerminator(t *testing.T) {
	s := Snapshot{
		CPUName: "AMD Ryzen", HasCPU: true, CPUTemp: 55, CPULoad: 30,
		HasRAM: true, RAMUsed: 8 << 30, RAMTotal: 16 << 30,
		HasDisk: true, DiskUsed: 1 << 30, DiskTotal: 2 << 30,
		GPUs: []Gpu{{Temp: 45, HasFan: true, HasMem: true, MemUsed: 1 << 30, MemTotal: 24 << 30}},
	}
	rle := Render(s)
	if len(rle) < 8 {
		t.Fatal("RLE too short")
	}
	for _, b := range rle[len(rle)-4:] {
		if b != 0 {
			t.Fatalf("missing 4-byte terminator: %x", rle[len(rle)-4:])
		}
	}
}

func TestBuildCanvasBars(t *testing.T) {
	s := Snapshot{
		HasCPU: true, CPUTemp: 60, // row 0, pct = 50
		HasRAM: true, RAMUsed: 8 << 30, RAMTotal: 16 << 30,
		HasDisk: true, DiskUsed: 1, DiskTotal: 2,
		GPUs: []Gpu{{Temp: 45, HasFan: true, HasMem: true, MemUsed: 12 << 30, MemTotal: 24 << 30}},
	}
	c := buildCanvas(s)

	label := "CPU TEMP"
	tw := canvas.TextWidth(label, 2)
	barX := 10 + tw + 6
	barW := 310 - barX
	barY := 18 + 2 // bar top = row 0 y + 2

	// Border pixel (white).
	if px := c.Image().RGBAAt(barX, barY); px.R != 255 || px.G != 255 || px.B != 255 {
		t.Fatalf("bar border = %v, want white", px)
	}
	// Filled area near the left edge: pct 50 → heat color (255,255,0).
	if px := c.Image().RGBAAt(barX+3, barY+5); px.R != 255 || px.G != 255 || px.B != 0 {
		t.Fatalf("bar fill = %v, want yellow", px)
	}
	// Right edge inside the bar: beyond fill (pct 50) → dark gray.
	if px := c.Image().RGBAAt(barX+barW-3, barY+5); px.R != 48 || px.G != 48 || px.B != 48 {
		t.Fatalf("bar inner = %v, want dark gray", px)
	}
}
