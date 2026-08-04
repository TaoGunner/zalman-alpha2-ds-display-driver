package theme

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func tinyJPEG(n int) []byte {
	return []byte{0xff, 0xd8, byte(n), 0xff, 0xd9}
}

func TestPackParseRoundTrip(t *testing.T) {
	frames := [][]byte{tinyJPEG(1), tinyJPEG(2), tinyJPEG(3)}
	data, err := Pack(frames, 15)
	if err != nil {
		t.Fatal(err)
	}

	fps, got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if fps != 15 {
		t.Errorf("fps = %d, want 15", fps)
	}
	if len(got) != len(frames) {
		t.Fatalf("frames = %d, want %d", len(got), len(frames))
	}
	for i, f := range got {
		if !bytes.Equal(f, frames[i]) {
			t.Errorf("frame %d differs", i)
		}
	}
}

func TestPackLayout(t *testing.T) {
	frames := [][]byte{tinyJPEG(1), tinyJPEG(2)}
	data, err := Pack(frames, 15)
	if err != nil {
		t.Fatal(err)
	}

	wantOffset := HeaderSize + 4*len(frames)
	if got := binary.BigEndian.Uint32(data[24:28]); got != uint32(wantOffset) {
		t.Errorf("data offset = %d, want %d", got, wantOffset)
	}
	if got := binary.BigEndian.Uint32(data[8:12]); got != DisplayWidth {
		t.Errorf("width = %d, want %d", got, DisplayWidth)
	}
	if got := binary.BigEndian.Uint32(data[12:16]); got != DisplayHeight {
		t.Errorf("height = %d, want %d", got, DisplayHeight)
	}
	if got := binary.BigEndian.Uint32(data[16:20]); got != 15 {
		t.Errorf("fps = %d, want 15", got)
	}
	if got := binary.BigEndian.Uint32(data[20:24]); got != uint32(len(frames)) {
		t.Errorf("count = %d, want %d", got, len(frames))
	}
	// size table entries
	if got := binary.BigEndian.Uint32(data[HeaderSize:]); got != uint32(len(frames[0])) {
		t.Errorf("size[0] = %d, want %d", got, len(frames[0]))
	}
	if got := binary.BigEndian.Uint32(data[HeaderSize+4:]); got != uint32(len(frames[1])) {
		t.Errorf("size[1] = %d, want %d", got, len(frames[1]))
	}
	// frames + trailer
	want := wantOffset + len(frames[0]) + len(frames[1]) + 8
	if len(data) != want {
		t.Errorf("file size = %d, want %d", len(data), want)
	}
	body := append(append(append([]byte{}, frames[0]...), frames[1]...), trailer...)
	if !bytes.Equal(data[wantOffset:], body) {
		t.Error("frames/trailer section differs")
	}
}

func TestPackErrors(t *testing.T) {
	if _, err := Pack(nil, 15); err == nil {
		t.Error("empty frames: want error")
	}
	if _, err := Pack([][]byte{tinyJPEG(1)}, 0); err == nil {
		t.Error("zero fps: want error")
	}
	if _, err := Pack([][]byte{{0x00, 0x01}}, 15); err == nil {
		t.Error("bad jpeg: want error")
	}
}

func TestParseErrors(t *testing.T) {
	data, _ := Pack([][]byte{tinyJPEG(1)}, 15)

	if _, _, err := Parse(nil); err == nil {
		t.Error("empty: want error")
	}
	corrupt := append([]byte{}, data...)
	corrupt[0] = 0x00
	if _, _, err := Parse(corrupt); err == nil {
		t.Error("bad magic: want error")
	}
	corrupt = append([]byte{}, data...)
	corrupt[len(corrupt)-1] = 0x00
	if _, _, err := Parse(corrupt); err == nil {
		t.Error("bad trailer: want error")
	}
}
