// Package canvas provides a pixel buffer with drawing primitives (lines,
// rects, circles, triangles, grids, bitmaps) for the display overlay. Frames
// are encoded with package rle and sent via Display.SetOverlay/UpdateOverlay.
package canvas

import (
	"image"
	"math"

	"zalman-alpha2-ds-display-driver/pkg/rle"
)

// Color is an RGBA color. Alpha 0 means transparent, which the overlay's
// blend mode (SS=04) leaves untouched.
type Color struct {
	R, G, B, A uint8
}

// RGB returns a fully opaque color.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, A: 255} }

// RGBA returns a color with an explicit alpha.
func RGBA(r, g, b, a uint8) Color { return Color{R: r, G: g, B: b, A: a} }

// Canvas is a WxH RGBA pixel buffer.
type Canvas struct {
	rgba *image.RGBA
	w, h int
}

// New returns an empty (fully transparent) canvas.
func New(w, h int) *Canvas {
	if w <= 0 || h <= 0 {
		w, h = 1, 1
	}
	return &Canvas{rgba: image.NewRGBA(image.Rect(0, 0, w, h)), w: w, h: h}
}

// Image returns the underlying RGBA image.
func (c *Canvas) Image() *image.RGBA { return c.rgba }

// Set writes one pixel, ignoring coordinates outside the canvas.
func (c *Canvas) Set(x, y int, col Color) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	off := c.rgba.PixOffset(x, y)
	c.rgba.Pix[off+0] = col.R
	c.rgba.Pix[off+1] = col.G
	c.rgba.Pix[off+2] = col.B
	c.rgba.Pix[off+3] = col.A
}

// Fill paints the whole canvas with a color.
func (c *Canvas) Fill(col Color) {
	for i := 0; i < len(c.rgba.Pix); i += 4 {
		c.rgba.Pix[i] = col.R
		c.rgba.Pix[i+1] = col.G
		c.rgba.Pix[i+2] = col.B
		c.rgba.Pix[i+3] = col.A
	}
}

// Clear resets the whole canvas to transparent.
func (c *Canvas) Clear() { c.Fill(Color{}) }

// FillRect paints the rectangle (x, y, w, h).
func (c *Canvas) FillRect(x, y, w, h int, col Color) {
	if w <= 0 || h <= 0 {
		return
	}
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			c.Set(xx, yy, col)
		}
	}
}

// DrawRect draws a 1px outline of the rectangle (x, y, w, h).
func (c *Canvas) DrawRect(x, y, w, h int, col Color) {
	if w <= 0 || h <= 0 {
		return
	}
	c.DrawLine(x, y, x+w-1, y, col)
	c.DrawLine(x, y+h-1, x+w-1, y+h-1, col)
	c.DrawLine(x, y, x, y+h-1, col)
	c.DrawLine(x+w-1, y, x+w-1, y+h-1, col)
}

// DrawLine draws a line between two points (Bresenham).
func (c *Canvas) DrawLine(x1, y1, x2, y2 int, col Color) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	sx, sy := 1, 1
	if x2 < x1 {
		sx = -1
	}
	if y2 < y1 {
		sy = -1
	}
	err := dx - dy
	for {
		c.Set(x1, y1, col)
		if x1 == x2 && y1 == y2 {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

// DrawCircle draws a 1px outline of a circle (midpoint).
func (c *Canvas) DrawCircle(cx, cy, r int, col Color) {
	if r < 0 {
		return
	}
	x, y, d := 0, r, 3-2*r
	for x <= y {
		c.Set(cx+x, cy+y, col)
		c.Set(cx-x, cy+y, col)
		c.Set(cx+x, cy-y, col)
		c.Set(cx-x, cy-y, col)
		c.Set(cx+y, cy+x, col)
		c.Set(cx-y, cy+x, col)
		c.Set(cx+y, cy-x, col)
		c.Set(cx-y, cy-x, col)
		if d < 0 {
			d += 4*x + 6
		} else {
			d += 4*(x-y) + 10
			y--
		}
		x++
	}
}

// FillCircle fills a circle.
func (c *Canvas) FillCircle(cx, cy, r int, col Color) {
	if r < 0 {
		return
	}
	for y := -r; y <= r; y++ {
		dx := int(math.Sqrt(float64(r*r - y*y)))
		c.DrawLine(cx-dx, cy+y, cx+dx, cy+y, col)
	}
}

// FillTriangle fills a triangle given its three vertices.
func (c *Canvas) FillTriangle(x0, y0, x1, y1, x2, y2 int, col Color) {
	minX := min(min(x0, x1), x2)
	maxX := max(max(x0, x1), x2)
	minY := min(min(y0, y1), y2)
	maxY := max(max(y0, y1), y2)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if inTriangle(x, y, x0, y0, x1, y1, x2, y2) {
				c.Set(x, y, col)
			}
		}
	}
}

// DrawGrid draws vertical and horizontal lines every step pixels.
func (c *Canvas) DrawGrid(step int, col Color) {
	if step <= 0 {
		return
	}
	for x := 0; x < c.w; x += step {
		c.DrawLine(x, 0, x, c.h-1, col)
	}
	for y := 0; y < c.h; y += step {
		c.DrawLine(0, y, c.w-1, y, col)
	}
}

// DrawBitmap copies src onto the canvas at (x, y). Transparent pixels are
// skipped so sprites can overlay a background without clearing it.
func (c *Canvas) DrawBitmap(x, y int, src image.Image) {
	bounds := src.Bounds()
	for sy := bounds.Min.Y; sy < bounds.Max.Y; sy++ {
		for sx := bounds.Min.X; sx < bounds.Max.X; sx++ {
			r, g, b, a := src.At(sx, sy).RGBA()
			if a == 0 {
				continue
			}
			c.Set(x+sx-bounds.Min.X, y+sy-bounds.Min.Y, Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)})
		}
	}
}

// EncodeRLE encodes the canvas into the overlay RLE payload.
func (c *Canvas) EncodeRLE() []byte {
	return rle.EncodeRLE(c.rgba)
}

// inTriangle reports whether (x, y) is inside the triangle: the point is on
// the same side of every edge (same sign of the three cross products).
func inTriangle(x, y, x0, y0, x1, y1, x2, y2 int) bool {
	s1 := (x1-x0)*(y-y0) - (y1-y0)*(x-x0)
	s2 := (x2-x1)*(y-y1) - (y2-y1)*(x-x1)
	s3 := (x0-x2)*(y-y2) - (y0-y2)*(x-x2)
	return (s1 >= 0 && s2 >= 0 && s3 >= 0) || (s1 <= 0 && s2 <= 0 && s3 <= 0)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
