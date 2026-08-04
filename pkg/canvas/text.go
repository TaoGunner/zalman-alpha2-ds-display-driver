package canvas

import (
	"image"
	"image/color"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// DrawText renders text in the standard 7x13 bitmap font with its top-left at
// (x, y), scaled by scale (1 = native size). Unsupported characters render as
// a space.
func (c *Canvas) DrawText(x, y, scale int, text string, clr Color) {
	if img := renderText(text, scale, clr); img != nil {
		c.DrawBitmap(x, y, img)
	}
}

// DrawTextOutline renders text with a 1px outline for contrast over any
// background: the outline copy is stamped at the 8 neighbours, then the text
// itself on top.
func (c *Canvas) DrawTextOutline(x, y, scale int, text string, clr, outline Color) {
	img := renderText(text, scale, clr)
	if img == nil {
		return
	}
	if out := renderText(text, scale, outline); out != nil {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				c.DrawBitmap(x+dx, y+dy, out)
			}
		}
	}
	c.DrawBitmap(x, y, img)
}

// renderText rasterizes text at scale into an RGBA image. Returns nil if the
// text is empty or has no advance.
func renderText(text string, scale int, clr Color) *image.RGBA {
	if scale <= 0 {
		scale = 1
	}
	b, _ := font.BoundString(basicfont.Face7x13, text)
	w := b.Max.X.Ceil() - b.Min.X.Floor()
	h := b.Max.Y.Ceil() - b.Min.Y.Floor()
	if w <= 0 || h <= 0 {
		return nil
	}
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	d := &font.Drawer{
		Dst:  tmp,
		Src:  image.NewUniform(color.RGBA{R: clr.R, G: clr.G, B: clr.B, A: clr.A}),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(-b.Min.X.Floor(), -b.Min.Y.Floor()),
	}
	d.DrawString(text)
	if scale > 1 {
		scaled := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
		draw.NearestNeighbor.Scale(scaled, scaled.Bounds(), tmp, tmp.Bounds(), draw.Over, nil)
		tmp = scaled
	}
	return tmp
}

// TextWidth returns the width in pixels of text at the given scale.
func TextWidth(text string, scale int) int {
	if scale <= 0 {
		scale = 1
	}
	b, _ := font.BoundString(basicfont.Face7x13, text)
	return (b.Max.X.Ceil() - b.Min.X.Floor()) * scale
}
