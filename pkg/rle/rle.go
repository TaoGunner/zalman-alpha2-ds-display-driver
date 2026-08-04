// Package rle encodes images into the display's overlay RLE payload format
// (CNT|OP records of BGRA pixels).
package rle

import (
	"image"
)

// EncodeRLE encodes an RGBA image into the overlay RLE payload: records of
// CNT (u24 LE) | OP, where OP 01 = CNT literal BGRA pixels, OP 02 = CNT
// pixels of a single BGRA color, and the stream ends with a 4-byte
// terminator. Pixels are converted RGBA → BGRA.
func EncodeRLE(img *image.RGBA) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	var data, lit []byte
	flushLit := func() {
		if len(lit) == 0 {
			return
		}
		cnt := len(lit) / 4
		data = append(data, byte(cnt), byte(cnt>>8), byte(cnt>>16), 0x01)
		data = append(data, lit...)
		lit = lit[:0]
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := img.PixOffset(x, y)
			// Scan the row for a run of equal pixels (runs never span rows —
			// the display consumes pixels line by line, so this is a safe bound).
			runStart := x
			for x+1 < w {
				if !pixelsEqual(img.Pix[off:off+4], img.Pix[img.PixOffset(x+1, y):img.PixOffset(x+1, y)+4]) {
					break
				}
				x++
			}
			runLen := x - runStart + 1
			c := img.Pix[off : off+4]
			if runLen >= 2 {
				// A run is emitted as a fill record (OP 02); pending literals
				// must be flushed first so the pixel order stays correct.
				flushLit()
				data = append(data, byte(runLen), byte(runLen>>8), byte(runLen>>16), 0x02)
				data = append(data, c[2], c[1], c[0], c[3])
			} else {
				// Single pixels accumulate into one literal record (OP 01),
				// flushed when it grows too large for one record.
				lit = append(lit, c[2], c[1], c[0], c[3])
				if len(lit)/4 >= 4096 {
					flushLit()
				}
			}
		}
	}
	flushLit()
	return append(data, 0, 0, 0, 0)
}

func pixelsEqual(a, b []byte) bool {
	return a[0] == b[0] && a[1] == b[1] && a[2] == b[2] && a[3] == b[3]
}
