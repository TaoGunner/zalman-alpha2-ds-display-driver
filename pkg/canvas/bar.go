package canvas

// HeatColor maps a percentage 0–100 to a green→yellow→red heat ramp.
func HeatColor(pct float64) Color {
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	var r, g uint8
	if pct <= 50 {
		r = uint8(255 * pct / 50)
		g = 255
	} else {
		r = 255
		g = uint8(255 * (100 - pct) / 50)
	}
	return RGB(r, g, 0)
}

// DrawBar draws a progress bar with a 2px white border, a dark background, a
// fill proportional to pct (0–100) and an optional centered label in the 1x
// font with a black outline.
func (c *Canvas) DrawBar(x, y, w, h int, pct float64, fill Color, label string) {
	if w <= 0 || h <= 0 {
		return
	}
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	c.FillRect(x, y, w, h, RGB(48, 48, 48))
	c.FillRect(x, y, w, 2, RGB(255, 255, 255))
	c.FillRect(x, y+h-2, w, 2, RGB(255, 255, 255))
	c.FillRect(x, y, 2, h, RGB(255, 255, 255))
	c.FillRect(x+w-2, y, 2, h, RGB(255, 255, 255))
	if fillW := int(float64(w-4) * pct / 100); fillW > 0 {
		c.FillRect(x+2, y+2, fillW, h-4, fill)
	}
	if label != "" {
		if tw := TextWidth(label, 1); tw <= w-4 {
			c.DrawTextOutline(x+(w-tw)/2, y+(h-13)/2, 1, label, RGB(255, 255, 255), RGB(0, 0, 0))
		}
	}
}
