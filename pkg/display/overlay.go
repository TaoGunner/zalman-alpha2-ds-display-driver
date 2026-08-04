package display

import (
	"encoding/binary"
	"errors"
)

const (
	dispWidth  = 320
	dispHeight = 320

	// Overlay frame types (header byte 1, §6.4): 03 = full replace,
	// 04 = blend over the previous layer (A=0 leaves old pixels untouched).
	overlayReplace = 0x03
	overlayUpdate  = 0x04
)

// SetOverlay replaces the whole overlay layer with an RLE frame (SS=03).
// rle is the encoded payload including the 4-byte terminator.
func (d *usbDisplay) SetOverlay(rle []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ready(); err != nil {
		return err
	}
	return d.sendOverlayFrame(overlayReplace, rle)
}

// UpdateOverlay blends an RLE frame over the current overlay (SS=04):
// pixels with A=0 do not modify the previous layer.
func (d *usbDisplay) UpdateOverlay(rle []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ready(); err != nil {
		return err
	}
	return d.sendOverlayFrame(overlayUpdate, rle)
}

// ClearOverlay wipes the overlay layer (full-transparent RLE frame).
func (d *usbDisplay) ClearOverlay() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ready(); err != nil {
		return err
	}
	return d.sendRleClear()
}

// sendOverlayFrame writes one overlay frame: begin marker → header → RLE data
// → terminator. Must be called with mu held.
func (d *usbDisplay) sendOverlayFrame(layer byte, rle []byte) error {
	if len(rle) == 0 {
		return errors.New("overlay: empty RLE")
	}
	if _, err := d.write(make([]byte, 16)); err != nil {
		return err
	}
	header := make([]byte, 16)
	header[0] = 0x07
	header[1] = layer
	binary.LittleEndian.PutUint32(header[4:8], uint32(len(rle)))
	binary.LittleEndian.PutUint16(header[12:14], dispWidth)
	binary.LittleEndian.PutUint16(header[14:16], dispHeight)
	if _, err := d.write(header); err != nil {
		return err
	}
	if _, err := d.write(rle); err != nil {
		return err
	}
	_, err := d.write([]byte{0x00})
	return err
}
