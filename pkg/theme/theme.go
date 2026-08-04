// Package theme packs 320x320 JPEG frames into the .th theme container used by
// the display's flash-loading mode (see refs/alpha2ds/doc/DEVICE.md §4).
//
// Format: 8-byte magic, 5 big-endian uint32 fields (width, height, fps,
// frame count, data offset), 5 reserved bytes, an N×u32 BE size table, the
// JPEG frames concatenated back-to-back, and an 8-byte trailer.
package theme

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// DisplayWidth and DisplayHeight are the fixed theme dimensions.
	DisplayWidth  = 320
	DisplayHeight = 320

	// HeaderSize is the offset of the frame size table; grows by 4 per frame.
	HeaderSize = 0x21
)

var (
	magic   = []byte{0xff, 0xfd, 0xfd, 0xfd, 0xfd, 0xfd, 0xfd, 0xff}
	trailer = []byte{0xfd, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xfd}
)

// Pack concatenates the JPEG frames into a .th theme at the given fps.
// Every frame must be a complete JPEG (starts with ff d8, ends with ff d9).
func Pack(frames [][]byte, fps int) ([]byte, error) {
	if fps <= 0 {
		return nil, errors.New("th: fps must be positive")
	}
	if len(frames) == 0 {
		return nil, errors.New("th: no frames")
	}

	dataOffset := HeaderSize + 4*len(frames)
	buf := make([]byte, 0, dataOffset+trailerLen(frames))

	buf = append(buf, magic...)
	for _, v := range []uint32{DisplayWidth, DisplayHeight, uint32(fps), uint32(len(frames)), uint32(dataOffset)} {
		buf = appendU32BE(buf, v)
	}
	buf = append(buf, make([]byte, 5)...)

	for i, frame := range frames {
		if !validJPEG(frame) {
			return nil, fmt.Errorf("th: frame %d is not a complete JPEG", i)
		}
		buf = appendU32BE(buf, uint32(len(frame)))
	}
	for _, frame := range frames {
		buf = append(buf, frame...)
	}
	buf = append(buf, trailer...)
	return buf, nil
}

// Parse unpacks a .th theme, verifying its structure, and returns the fps and
// the individual JPEG frames.
func Parse(data []byte) (fps int, frames [][]byte, err error) {
	if len(data) < HeaderSize+4 {
		return 0, nil, errors.New("th: file too short")
	}
	if string(data[:8]) != string(magic) {
		return 0, nil, errors.New("th: bad magic")
	}
	width := binary.BigEndian.Uint32(data[8:12])
	height := binary.BigEndian.Uint32(data[12:16])
	fps = int(binary.BigEndian.Uint32(data[16:20]))
	count := int(binary.BigEndian.Uint32(data[20:24]))
	dataOffset := int(binary.BigEndian.Uint32(data[24:28]))
	if width != DisplayWidth || height != DisplayHeight {
		return 0, nil, fmt.Errorf("th: unsupported dimensions %dx%d", width, height)
	}
	if count == 0 {
		return 0, nil, errors.New("th: no frames")
	}
	if dataOffset != HeaderSize+4*count {
		return 0, nil, fmt.Errorf("th: bad data offset %d", dataOffset)
	}
	if len(data) < dataOffset+8 {
		return 0, nil, errors.New("th: truncated size table")
	}

	sizes := make([]int, count)
	total := 0
	for i := range sizes {
		sizes[i] = int(binary.BigEndian.Uint32(data[HeaderSize+i*4:]))
		total += sizes[i]
	}
	if dataOffset+total+8 != len(data) {
		return 0, nil, fmt.Errorf("th: size mismatch (%d+%d+8 != %d)", dataOffset, total, len(data))
	}
	if string(data[len(data)-8:]) != string(trailer) {
		return 0, nil, errors.New("th: bad trailer")
	}

	frames = make([][]byte, count)
	off := dataOffset
	for i, size := range sizes {
		frames[i] = data[off : off+size]
		off += size
		if !validJPEG(frames[i]) {
			return 0, nil, fmt.Errorf("th: frame %d is not a complete JPEG", i)
		}
	}
	return fps, frames, nil
}

func appendU32BE(buf []byte, v uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return append(buf, b[:]...)
}

func validJPEG(b []byte) bool {
	return len(b) >= 4 && b[0] == 0xff && b[1] == 0xd8 && b[len(b)-2] == 0xff && b[len(b)-1] == 0xd9
}

func trailerLen(frames [][]byte) int {
	n := 0
	for _, f := range frames {
		n += len(f)
	}
	return n
}
