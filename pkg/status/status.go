// Package status renders system readings into the overlay RLE payload:
// rows of a label and a heat-colored progress bar (see canvas.DrawBar),
// following the layout of the reference driver.
package status

import (
	"fmt"

	"zalman-alpha2-ds-display-driver/pkg/canvas"
)

const (
	width  = 320
	height = 320

	rowH = 30 // vertical pitch between bar rows
	barH = 22 // bar height

	tempMin = 30.0 // temp bar scale, °C
	tempMax = 90.0
)

// Gpu holds the readings of a single GPU. Fan/Mem rows are only rendered when
// the corresponding Has* flag is set (hwmon GPUs expose temperature only).
// Name is drawn in gray at the top, like the CPU model.
type Gpu struct {
	Name     string
	Temp     float64
	FanRPM   uint32
	FanPct   uint32
	MemUsed  uint64
	MemTotal uint64
	HasFan   bool
	HasMem   bool
}

// Snapshot is one set of system readings to render.
type Snapshot struct {
	CPUName   string
	CPUTemp   float64
	CPULoad   float64
	HasCPU    bool
	RAMUsed   uint64
	RAMTotal  uint64
	HasRAM    bool
	DiskUsed  uint64
	DiskTotal uint64
	HasDisk   bool
	GPUs      []Gpu
}

// Render draws the snapshot and returns the overlay RLE payload (including
// the 4-byte terminator) ready for Display.SetOverlay.
func Render(s Snapshot) []byte {
	return buildCanvas(s).EncodeRLE()
}

// row is one rendered line: a 2x label on the left and a heat-colored bar
// with barText centered on the right. An empty barText falls back to "N%".
type row struct {
	label   string
	pct     float64
	barText string
}

// rowsFor builds the row list from a snapshot, skipping sensors that are
// missing (Has* unset) or have no meaningful total.
func rowsFor(s Snapshot) []row {
	var rows []row
	if s.HasCPU {
		rows = append(rows,
			row{label: "CPU TEMP", pct: barPct(tempMin, tempMax, s.CPUTemp), barText: fmt.Sprintf("%.0f C", s.CPUTemp)},
			row{label: "CPU LOAD", pct: clampPct(s.CPULoad)},
		)
	}
	if s.HasRAM && s.RAMTotal > 0 {
		pct := clampPct(float64(s.RAMUsed) / float64(s.RAMTotal) * 100)
		rows = append(rows, row{label: "RAM", pct: pct, barText: fmt.Sprintf("%.1f/%.1f GB", gb(s.RAMUsed), gb(s.RAMTotal))})
	}
	if s.HasDisk && s.DiskTotal > 0 {
		pct := clampPct(float64(s.DiskUsed) / float64(s.DiskTotal) * 100)
		rows = append(rows, row{label: "DISK", pct: pct, barText: fmt.Sprintf("%.1f/%.1f GB", gb(s.DiskUsed), gb(s.DiskTotal))})
	}
	for i, g := range s.GPUs {
		// With several GPUs, number them (GPU0, GPU1, …); a single GPU stays "GPU".
		prefix := "GPU"
		if len(s.GPUs) > 1 {
			prefix = fmt.Sprintf("GPU%d", i)
		}
		rows = append(rows, row{label: prefix + " TEMP", pct: barPct(tempMin, tempMax, g.Temp), barText: fmt.Sprintf("%.0f C", g.Temp)})
		if g.HasFan {
			rows = append(rows, row{label: prefix + " FAN", pct: clampPct(float64(g.FanPct)), barText: fanLabel(g.FanRPM, g.FanPct)})
		}
		if g.HasMem && g.MemTotal > 0 {
			pct := clampPct(float64(g.MemUsed) / float64(g.MemTotal) * 100)
			rows = append(rows, row{label: prefix + " MEM", pct: pct, barText: fmt.Sprintf("%.1f/%.1f GB", gb(g.MemUsed), gb(g.MemTotal))})
		}
	}
	return rows
}

// buildCanvas draws the whole frame: model names in gray at the top, then
// one row (label + bar) per sensor below. Rows that would fall off the bottom
// of the screen are dropped.
func buildCanvas(s Snapshot) *canvas.Canvas {
	c := canvas.New(width, height)
	c.Clear()

	// Model names in gray, 1x, top of the screen: CPU then each GPU.
	topY := 2
	drawName := func(name string) {
		c.DrawText(10, topY, 1, clipName(name), canvas.RGB(128, 128, 128))
		topY += 16
	}
	if s.CPUName != "" {
		drawName(s.CPUName)
	}
	for _, g := range s.GPUs {
		if g.Name != "" {
			drawName(g.Name)
		}
	}

	barY := topY + 2
	for i, r := range rowsFor(s) {
		if barY+i*rowH+barH > height {
			break // rows that do not fit are dropped
		}
		drawRow(c, barY+i*rowH, r)
	}
	return c
}

// drawRow draws one label + bar line. The bar starts right after the label
// (with a small gap); if the label leaves no room the bar gets a minimum width.
func drawRow(c *canvas.Canvas, y int, r row) {
	tw := canvas.TextWidth(r.label, 2)
	c.DrawText(10, y, 2, r.label, canvas.RGB(255, 255, 255))
	barX := 10 + tw + 6
	barW := 310 - barX
	if barW < 40 {
		barW = 40
	}
	label := r.barText
	if label == "" {
		label = fmt.Sprintf("%d%%", int(r.pct+0.5))
	}
	c.DrawBar(barX, y+2, barW, barH, r.pct, canvas.HeatColor(r.pct), label)
}

// clipName truncates a CPU model to fit the 320 px width in the 1x font
// (7 px/char → 44 chars).
func clipName(s string) string {
	if len(s) > 44 {
		return s[:41] + "..."
	}
	return s
}

// barPct maps a value on the [min,max] scale to a 0–100 percentage.
func barPct(min, max, cur float64) float64 {
	if max <= min {
		return 0
	}
	return clampPct((cur - min) / (max - min) * 100)
}

// clampPct bounds a percentage to 0–100.
func clampPct(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// gb converts a byte count to GiB for display.
func gb(b uint64) float64 {
	return float64(b) / (1024 * 1024 * 1024)
}

// fanLabel renders the fan reading: RPM when available, otherwise percent.
func fanLabel(rpm, pct uint32) string {
	if rpm > 0 {
		return fmt.Sprintf("%d RPM", rpm)
	}
	return fmt.Sprintf("%d%%", pct)
}
