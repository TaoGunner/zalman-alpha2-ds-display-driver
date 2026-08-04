package display

import (
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/gousb"
)

// CDC ACM: host-to-class request type and command codes.
const (
	reqTypeHostToClass = 0x21
	cdcSetLineCoding   = 0x20
	cdcSetLineState    = 0x22
)

// lineCoding1M is SET_LINE_CODING: 1 000 000 baud, 1 stop bit, no parity, 8 data bits.
var lineCoding1M = []byte{0x40, 0x42, 0x0F, 0x00, 0x00, 0x00, 0x08}

// Handshake bulk messages (16 bytes each, one message per transfer).
var (
	vrfy0 = []byte{0x01, 'H', 'W', 'C', 'X', '-', 'T', 'E', 'C', 'H', '-', 'V', 'R', 'F', 'Y', '0'}
	vrfy1 = []byte{0x01, 'H', 'W', 'C', 'X', '-', 'T', 'E', 'C', 'H', '-', 'V', 'R', 'F', 'Y', '1'}
	ack   = []byte{0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
)

// makeToken returns the 16-byte handshake token: 0x01 + a 15-byte body of
// random bytes constrained by buildToken. The firmware validates the pattern;
// a fully random token is rejected (verified live, 2026-08-03).
func makeToken() []byte {
	body := make([]byte, 15)
	if _, err := rand.Read(body); err != nil {
		panic(err)
	}
	return append([]byte{0x01}, buildToken(body)...)
}

// buildToken enforces the byte relationships from the official LcdComm.dll
// algorithm (0x180002775):
//
//	b[3]  = (b[1] + b[2]) ^ b[0]
//	b[7]  = (b[4] + b[5]) ^ b[6]
//	b[8]  = ^b[9]
//	b[10] = neg(sum b[0..9])
func buildToken(body []byte) []byte {
	body[3] = (body[1] + body[2]) ^ body[0]
	body[7] = (body[4] + body[5]) ^ body[6]
	body[8] = ^body[9]
	var s byte
	for _, b := range body[:10] {
		s += b
	}
	body[10] = -s
	return body
}

// Handshake opens the USB connection and performs the full initialization:
// CDC-init (1 Mbit/s, 8N1) → VRFY0 → VRFY1 → TOKEN → ACK → BEGIN.
// Must be called before any commands; calling it twice fails.
//
// If the device stopped consuming transfers (e.g. it was left mid-flash), the
// first init attempt times out and is retried once after a USB port reset.
func (d *usbDisplay) Handshake() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.isHandshaked {
		return errors.New("handshake already performed")
	}
	// Allow reopening a previously closed session (device replug).
	d.isClosed = false

	if err := d.initSession(); err != nil {
		// A device that stopped consuming transfers (e.g. left mid-flash)
		// times out; recover with a USB port reset and retry once.
		if errors.Is(err, gousb.TransferCancelled) && d.resetDevice() == nil {
			err = d.initSession()
		}
		if err != nil {
			return err
		}
	}
	d.isHandshaked = true
	return nil
}

// initSession opens the connection and runs the full init sequence. On failure
// it releases the claimed resources.
func (d *usbDisplay) initSession() error {
	if err := d.openDevice(); err != nil {
		return err
	}
	if err := d.cdcInit(); err != nil {
		d.release()
		return err
	}
	if err := d.claimDataInterface(); err != nil {
		d.release()
		return err
	}
	if err := d.verify(); err != nil {
		d.release()
		return err
	}
	return nil
}

// resetDevice releases the connection and performs a USB port reset, which
// unsticks a device that stopped consuming transfers. After the reset the
// device re-enumerates and the init sequence must be redone.
func (d *usbDisplay) resetDevice() error {
	d.release()
	if d.isClosed {
		return errors.New("display closed")
	}

	ctx := gousb.NewContext()
	defer func() { _ = ctx.Close() }()
	devs, err := ctx.OpenDevices(func(desc *gousb.DeviceDesc) bool {
		return desc.Vendor == gousb.ID(vid) && desc.Product == gousb.ID(pid)
	})
	if err != nil {
		return err
	}
	if len(devs) == 0 {
		return fmt.Errorf("display %04x:%04x not found", vid, pid)
	}
	dev := devs[0]
	for _, extra := range devs[1:] {
		_ = extra.Close()
	}
	err = dev.Reset()
	_ = dev.Close()
	return err
}

// Close releases the USB resources and resets the connection state. It is
// safe to call multiple times.
func (d *usbDisplay) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.isClosed {
		return nil
	}
	d.isClosed = true
	d.isHandshaked = false
	d.release()
	return nil
}

// openDevice finds the device by VID:PID and opens the USB connection
// (context, device, configuration). Endpoints are set up in claimDataInterface.
func (d *usbDisplay) openDevice() error {
	ctx := gousb.NewContext()
	if ctx == nil {
		return errors.New("gousb: new context failed")
	}

	devs, err := ctx.OpenDevices(func(desc *gousb.DeviceDesc) bool {
		return desc.Vendor == gousb.ID(vid) && desc.Product == gousb.ID(pid)
	})
	if err != nil {
		_ = ctx.Close()
		return fmt.Errorf("open device: %w", err)
	}
	if len(devs) == 0 {
		_ = ctx.Close()
		return fmt.Errorf("display %04x:%04x not found", vid, pid)
	}
	dev := devs[0]
	for _, extra := range devs[1:] {
		_ = extra.Close()
	}

	if err := dev.SetAutoDetach(true); err != nil {
		_ = dev.Close()
		_ = ctx.Close()
		return fmt.Errorf("set auto detach: %w", err)
	}

	cfg, err := dev.Config(1)
	if err != nil {
		_ = dev.Close()
		_ = ctx.Close()
		return fmt.Errorf("config: %w", err)
	}

	d.ctx, d.dev, d.cfg = ctx, dev, cfg
	return nil
}

// cdcInit performs CDC VCP initialization (control transfers on interface 0).
// Without it the device returns STATUS_INVALID_DEVICE_STATE and ignores commands.
func (d *usbDisplay) cdcInit() error {
	intf0, err := d.cfg.Interface(0, 0)
	if err != nil {
		return fmt.Errorf("claim interface 0: %w", err)
	}
	defer intf0.Close()

	if _, err := d.dev.Control(reqTypeHostToClass, cdcSetLineCoding, 0, 0, lineCoding1M); err != nil {
		return fmt.Errorf("SET_LINE_CODING: %w", err)
	}
	if _, err := d.dev.Control(reqTypeHostToClass, cdcSetLineState, 0, 0, nil); err != nil {
		return fmt.Errorf("SET_CONTROL_LINE_STATE: %w", err)
	}
	return nil
}

// claimDataInterface claims the data interface (1) and gets the bulk OUT
// endpoint 0x02.
func (d *usbDisplay) claimDataInterface() error {
	intf, err := d.cfg.Interface(1, 0)
	if err != nil {
		return fmt.Errorf("claim interface 1: %w", err)
	}

	out, err := intf.OutEndpoint(bulkOutEP)
	if err != nil {
		intf.Close()
		return fmt.Errorf("out endpoint: %w", err)
	}

	d.intf, d.out = intf, out
	return nil
}

// verify performs the bulk handshake. Every message must be sent as a
// separate bulk transfer; they must not be coalesced.
func (d *usbDisplay) verify() error {
	for _, msg := range [][]byte{vrfy0, vrfy1, makeToken(), ack, make([]byte, 16)} {
		if _, err := d.write(msg); err != nil {
			return err
		}
	}
	return nil
}

// release closes USB resources in the correct order and nils the references.
func (d *usbDisplay) release() {
	if d.intf != nil {
		d.intf.Close()
		d.intf = nil
	}
	if d.cfg != nil {
		_ = d.cfg.Close()
		d.cfg = nil
	}
	if d.dev != nil {
		_ = d.dev.Close()
		d.dev = nil
	}
	if d.ctx != nil {
		_ = d.ctx.Close()
		d.ctx = nil
	}
	d.out = nil
}
