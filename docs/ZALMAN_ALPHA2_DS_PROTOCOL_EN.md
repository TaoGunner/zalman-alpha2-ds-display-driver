# Zalman Alpha 2 DS USB Display Protocol

| Parameter | Value |
|---|---|
| **Version:** | 1.0 |
| **Date:** | 2026-08-04 |
| **Status:** | confirmed by analysis of the native display-control DLL, USB captures, and live verification on the device |

---

## Table of contents

1. [Device](#1-device)
2. [Identification](#2-identification)
3. [Control architecture](#3-control-architecture)
4. [Transport and message framing](#4-transport-and-message-framing)
5. [USB initialization and handshake](#5-usb-initialization-and-handshake)
6. [The magic: handshake token and .th container](#6-the-magic-handshake-token-and-th-container)
7. [Protocol commands](#7-protocol-commands)
8. [Background layer (JPEG)](#8-background-layer-jpeg)
9. [Theme file format `.th`](#9-theme-file-format-th)
10. [Overlay layer (RLE, BGRA)](#10-overlay-layer-rle-bgra)
11. [Commands `08`: brightness, rotation, keep-alive](#11-commands-08-brightness-rotation-keep-alive)
12. [Value encoding](#12-value-encoding)
13. [Refresh period and timeout](#13-refresh-period-and-timeout)
14. [Connecting on Linux](#14-connecting-on-linux)
15. [Packet examples](#15-packet-examples)

---

## 1. Device

Zalman Alpha 2 DS — full-color display built into the liquid-cooling pump
(OEM controller **HWCX-TECH**, presumably STM32 with USB CDC ACM). Shows
themes (animations) and system information.

| Parameter | Value |
|----------|----------|
| Resolution | **320×320**, full-color IPS |
| Pixel | BGRA, 32 bits (frame buffer 409 600 B) |
| Background layer | JPEG (JFIF, SOF0, 3 components, 2 DQT), internal decoder |
| Overlay layer | RLE BGRA, alpha compositing over JPEG |
| Interface | USB 2.0 Full-Speed, class **CDC ACM** (Virtual COM Port) |
| Endpoints | bulk OUT `0x02` (commands), bulk IN `0x82` (responses), INT IN `0x81` (CDC notifications) |

The display is a **bulk device, not HID**. In working mode the IN endpoints are
silent (used only during the handshake) — there is no need to poll them.

---

## 2. Identification

| Parameter | Value |
|----------|----------|
| VID:PID | `0483:5740` (STMicroelectronics), `/dev/ttyACM*` (Linux, `cdc_acm` driver) / `COM5` (Windows, `usbser.sys`) |
| Descriptor string | `STM32 Virtual COM Port` |
| Manufacturer (bulk string) | `HWCX-TECH` |
| Display handshake response | `HWCX-TECH-320x320` (17 ASCII bytes) |
| Configuration | 2 interfaces: 0 — control (CDC), 1 — data (CDC-Data) |
| Interfaces | IF0 + INT IN `0x81` (8 B); IF1 + bulk IN `0x82` (64 B), bulk OUT `0x02` (64 B) |

> `0483:5740` is confirmed both on Linux (libusb) and by a fresh Windows
> connection capture (`refs/1_lcd_init_replug.pcapng`, GET_DESCRIPTOR response).

The DLL contains strings for other displays of the family
(`HWCX-TECH-VRFY3`, `HWCX-TECH-480x480`, `HWCXTECH-800x1280`) — the protocol
is common across the HWCX-TECH family.

---

## 3. Control architecture

On Windows the control is done by the **Zalman OZ** software (`Zalman OZ.exe` →
`LCD UI Software Service.exe`) with the libraries:

- **LcdComm.dll** (872 KB) — display USB protocol;
- **LCDSoftware.dll** (173 KB) — JPEG/RLE/UI;
- **XKWLib.dll** (119 KB) — sensors (`SetLedMode`, `SetFanSpeed`).

Configuration — `LcdConfig.ini`: `ImagePath` (path to `.th`), `Brightness`
(0–100), `Rotate` (0–3), `Interval` (1–5 s), widgets `IsTimeAnalog`,
`IsTimeDigital`, `IsCpuTempLoad`, `IsCpuClock`, `IsRamLoad`, `ForeColor`.

Key principles:

- **Two independent layers**, composited in hardware by alpha: JPEG background
  (bottom) and RLE overlay (top). The overlay updates independently of the
  background (~1×/s).
- **Message-oriented transport**: each logical message = a separate USB bulk
  transfer. Commands must not be coalesced into one buffer.
- **No CRC/checksums** — integrity is handled at the USB level.
- The background is output in three modes (static image / live stream / flash
  load with autonomous looping without a host) — see §8.
- Color/transparency are set **not by commands** but by RLE pixels (palette
  in the data stream), §10.4.

---

## 4. Transport and message framing

The protocol is message-oriented: **one message = one bulk transfer** on EP
`0x02`. Messages are distinguished by packet length:

| Length | Purpose |
|:---:|---|
| 16 bytes | command (opcode + parameters, zero padding) |
| 64 bytes | data (JPEG fragments, RLE data) |
| 1 byte | frame terminator `00` |
| 0 bytes (control) | CDC class requests (SET_LINE_CODING etc.) |

**Command table:**

| Opcode | Purpose |
|:---:|---|
| `02` | open background/theme/stream transfer (mode in parameters) |
| `05` | size of the next JPEG block, u32 **LE** |
| `06` | commit — finish the transfer |
| `07` | RLE overlay frame header |
| `08` | brightness / rotation / keep-alive |

**Frame boundaries are transaction boundaries** and cannot be coalesced:
the firmware parses each transfer separately. A command is always exactly 16
bytes (opcode + parameters + zeros); a 64-byte `08 …` packet is **not a
command** but RLE data inside a frame (token `08 00 00 01` = CNT=8, OP=01 —
literal 8 pixels).

**Endianness pitfall:** the JPEG length in CMD 05 is **little-endian**, while
all multi-byte fields of the `.th` container are **big-endian** (easy to get
wrong).

---

## 5. USB initialization and handshake

Runs **once per USB session**; repeating is ignored until a physical
reconnection (power cycle). Without it the device ignores commands.

### 5.1 Enumeration

Each connection = full enumeration with a **new USB address** (in the captures
11→18, 19→22). After `SET CONFIGURATION` — `SET_INTERFACE` (iface 0, alt 1).

### 5.2 CDC-init (control transfers, class requests)

```
SET_LINE_CODING (0x20):        first 57600 8N1, then 1 000 000 8N1
SET_CONTROL_LINE_STATE (0x22): DTR=0, RTS=0
```

Without switching the port to **1 Mbit/s** the device returns
`STATUS_INVALID_DEVICE_STATE` and ignores commands.

### 5.3 Bulk handshake

Each message is a separate bulk transfer on EP `0x02`:

```
H→D  01 48 57 43 58 2D 54 45 43 48 2D 56 52 46 59 30   ; 01 "HWCX-TECH-VRFY0"
H→D  01 48 57 43 58 2D 54 45 43 48 2D 56 52 46 59 31   ; 01 "HWCX-TECH-VRFY1"
H→D  01 <15-byte token, §6.1>                          ; challenge (pattern is validated)
D→H  48 57 43 58 2D 54 45 43 48 2D 33 32 30 78 33 32 30 ; "HWCX-TECH-320x320" (17 B, EP 0x82)
H→D  10 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00   ; ACK
H→D  00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00   ; begin marker of the first frame
```

- The `HWCX-TECH-320x320` response arrives **once per session** and **only for
  a valid token pattern**. On Linux (raw USB) the response **may not arrive** —
  a timeout is normal; the ACK must be sent anyway.
- Service string format: first byte `01` + ASCII/data (16 B). Exception — the
  display response: exactly 17 ASCII bytes **without** a prefix.
- The handshake ends with **16 zero bytes** — the begin marker of the first
  overlay frame (§10.1); no separate layer clear is sent.

### 5.4 Live driver (robustness)

The driver adds two mechanisms to the §5.3 scheme:

1. **Write timeout**: each bulk write is bounded by 5 s — a device that stopped
   consuming data (e.g. left mid-flash) yields a transfer-cancelled error
   instead of hanging forever.
2. **Auto-recovery**: on a transfer-cancelled error in the handshake the driver
   performs a USB port reset and repeats the initialization from scratch
   (enumeration → CDC → handshake).

---

## 6. The magic: handshake token and .th container

Two "magic" elements in the protocol: the **handshake token check bytes**
(validated by the firmware) and the **`.th` container magic/trailer**.

### 6.1 Handshake token — a pattern, not a constant

The firmware validates a **check-byte pattern**, not a specific value. The
official algorithm (reverse-engineered from LcdComm.dll):

```
Token body — 15 bytes:  b[0..14]
  b[ 3] = (b[1] + b[2]) ^ b[0]       ; check 1
  b[ 7] = (b[4] + b[5]) ^ b[6]       ; check 2
  b[ 8] = ^b[9]                      ; check 3 (bitwise NOT)
  b[10] = -sum(b[0..9])              ; check 4 (two's complement of the sum of the first 10)
Message = 0x01 + b[0..14]            ; exactly 16 bytes
```

- The base bytes come from the official software's RNG: LCG
  `seed = seed*0x343fd + 0x269ec3`, seed derived from a time hash. Each token
  is regenerated.
- **Verified on the live firmware** (VID:PID `0483:5740`): a fully random
  token → neither a response nor background loading; a fresh token per the
  algorithm → the `HWCX-TECH-320x320` response, background loads.
- The token `9e 19 5d e8 03 f6 e8 11 e0 1f 13`, previously thought to be
  "magic", is **one valid token of the algorithm** (all 4 derived bytes match),
  not a constant.

### 6.2 `.th` container — magic and trailer

```
magic   ff fd fd fd fd fd fd ff   (8 bytes, before the header)
trailer fd ff ff ff ff ff ff fd   (8 bytes, mirror of magic, at the end of the file)
```

The firmware/tools recognize a theme by the magic↔trailer pair; the header
between them is 5 u32 **BE** fields (see §9). Integrity check:
`data_offset + Σ(size_table) + 8 == file size`.

---

## 7. Protocol commands

Command format — a 16-byte block: `opcode + parameters + zeros`.

### 7.1 `02` — open background/theme transfer

Bytes 1 and 3 set the mode (**not** a constant):

| Command | byte1 | byte3 | Mode |
|---|---|---|---|
| `02 18 00 01` | 0x18 | 0x01 | static image |
| `02 18 00 F1` | 0x18 | 0xF1 | live stream (host pushes frames) |
| `02 <fps> <cnt_hi> <cnt_lo>` | fps | count u16 **BE** | flash load of a theme → autonomous looping without a host |

Theme flash: `fps` = byte 1 (0x1D=29, 0x3C=60), frame count — u16 BE in bytes
2–3 (Mansu: `02 1D 00 76` = 29 fps, 118 frames).

### 7.2 `05` — JPEG block size

```
05 00 00 00 [len u32 LE] 00 00 00 00 00 00 00 00
```

`len` — the exact JPEG length in bytes, **little-endian**. Sent before every
frame (static, stream, and theme flash alike).

### 7.3 `06` — commit

```
06 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
```

Finishes the transfer (static/stream/theme). After the commit the content
becomes active.

### 7.4 `07` — RLE overlay frame header

See §10.2. Opcode `07` opens an overlay frame.

### 7.5 `08` — brightness / rotation / keep-alive

See §11. Format `08 P1 P2 00…`; `0xFF` in a parameter position = "do not
change".

---

## 8. Background layer (JPEG)

### 8.1 Data blocks and padding

The official software pads the JPEG body with zeros **to a multiple of 64
bytes** (the last packet is 64 bytes, even after `ff d9`); `ff d8 ff` then
always ends up at the start of a packet. Verified on the background, the Mansu
theme, and animations.

Padding is a behavior of the official software, **not a protocol
requirement**: the driver sends a static JPEG as-is (size not a multiple of
64) and the load succeeds (live check). For a theme flash the driver still
pads every frame to 64, as in the official captures.

### 8.2 Static image

```
4× RLE clear → 02 18 00 01 → 05 [len LE] → JPEG → 00 → 06 → 08 FF 64
```

The sequence (the driver's too):
4× clear → START → SIZE → body → **terminator `00`** → commit → keep-alive
(brightness 100, so the backlight does not turn off after ~1 s without
commands).

JPEG limit ~8–12 KB (Q=75–85 for 320×320 gives 3–8 KB; larger may not
decode). The program **re-encodes** the image into its own JPEG (only the
black background image matched byte-for-byte).

### 8.3 Live stream

```
02 18 00 F1 → { 05 [len LE] → JPEG } × N → 06
```

Without per-frame `02`/`06`. Display memory is not used; when the host stops,
the picture freezes. There is no autonomous looping — a continuous stream is
required (up to ~130 frames/s to the port in the captures).

### 8.4 Flash load (autonomous looping)

```
02 <fps> <cnt_hi> <cnt_lo> → { 05 [len LE] → JPEG+pad } × count → 06
```

The frames are written to flash **once**; the display **loops the animation
itself** at the baked-in fps **without the host** (confirmed: the animation
plays, only keep-alive on the port, 0 JPEG bytes). This is the primary method
for animations. During the flash a keep-alive is woven in roughly every ~1 s.
The load speed is fixed at **~256–260 KB/s** (the limit is the USB bit rate,
not FPS).

---

## 9. Theme file format `.th`

Container: header + size table + concatenated JPEGs + trailer.
**All multi-byte fields are big-endian.**

```
Offset  Size  Field           Example (Mansu.th)
0x00    8     magic           ff fd fd fd fd fd fd ff
0x08    4     width  (u32 BE) 320
0x0C    4     height (u32 BE) 320
0x10    4     fps    (u32 BE) 29
0x14    4     frame_count    118
0x18    4     data_offset    505 (= header size)
0x1C    5     reserved       00 ×5
0x21    4·N   size_table     N × u32 BE (size of each JPEG)
data_off..    frames         N full 320×320 JPEGs in a row (no separators)
end      8     trailer        fd ff ff ff ff ff ff fd (mirror of magic)
```

- Integrity check: `data_offset + Σ(size_table) + 8 == file size`
- Each frame is a full JPEG (`ff d8 ff … ff d9`, JFIF, density 0x60)
- The frames inside `.th` are **byte-for-byte** identical to what goes to the
  display

```python
import struct
def parse_th(path):
    d = open(path, "rb").read()
    assert d[:8] == bytes.fromhex("fffdfdfdfdfdfdff")
    w, h, fps, n, hdr = struct.unpack(">IIIII", d[8:28])
    sizes = [struct.unpack(">I", d[33+i*4:37+i*4])[0] for i in range(n)]
    frames, off = [], hdr
    for s in sizes:
        frames.append(d[off:off+s]); off += s
    return fps, frames
```

---

## 10. Overlay layer (RLE, BGRA)

A second independent layer over the JPEG background, alpha composited. Updates
independently of the background (~1×/s). Sends pixels straight as RLE.

### 10.1 Transactional frame framing

One RLE frame = four separate transfers:

```
#1:  00 × 16                 ; begin marker (NOT required — see §10.5)
#2:  07 SS 00 00 …           ; header (16 bytes, §10.2)
#3:  <RLE data>              ; encoded pixels (§10.3)
#4:  00                      ; frame terminator (1 byte)
```

The header and data must not be coalesced — the firmware parses by transaction
boundaries.

### 10.2 Frame header (16 bytes)

```
07 SS 00 00  [len u32 LE]  00 00 00 00  40 01  40 01
│  │          │                          │      └ height 320 (u16 LE)
│  │          │                          └ width 320 (u16 LE)
│  │          └ RLE data length (bytes, LE)
│  └ SS — frame type: 03 = full (replace), 04 = update
└ frame marker = 0x07
```

### 10.3 RLE encoding

The stream decodes into a linear 320×320 = **102 400 pixel** buffer,
row-major. A record is 4 bytes: `CNT(u24 LE) | OP`.

| OP | Name | What follows in the stream |
|:---:|---|---|
| `01` | literal | `CNT` pixels (4 BGRA bytes each) |
| `02` | fill | 1 pixel (4 BGRA bytes) — repeat `CNT` times |
| `00` | terminator | end of stream (`CNT=0`) |

- **All 24 bits of `CNT` are the counter; bit 15 (`0x8000`) is NOT a flag**
- The sum of `CNT` for a **full** frame = 102 400; for partial widgets — less
- The RLE data length (`len`) includes records up to and including the
  terminator; the data is a multiple of 64 (zero-padded)

Example (fill 1000 white, 3 red, terminator):

```
E8 03 00 02  FF FF FF FF        ; fill 1000 × white
03 00 00 01  00 00 FF FF 00 00 FF FF 00 00 FF FF  ; literal 3 × red
00 00 00 00                     ; terminator
```

### 10.4 Frame types SS 03/04 — NOT two layers

| SS | Frame type | Display action |
|:---:|---|---|
| `03` | full frame (replace) | replace the overlay entirely |
| `04` | update | overlay on top; `A=0` leaves old pixels untouched |

The program sends a full frame `03` once when creating/changing a widget, then
incremental `04` frames (down to a single changing digit). The keep-alive
repeats the "active" frame type.

### 10.5 Clear and keep-alive

Overlay clear = full-frame RLE: `fill 102 400 transparent` + terminator. That
is exactly 12 bytes of RLE data (`len=12`):

```
00 90 01 02  00 00 00 00  00 00 00 00
│            │            └ terminator
│            └ transparent BGRA pixel (A=0)
└ CNT=0x00019000=102400, OP=02 (fill)
```

The official software sends exactly these frames constantly ~1×/s (previously
taken for a plain keep-alive) — they also serve as keep-alive. The driver
sends such clears before every JPEG load.

Details:

- **The begin marker is optional** — some frames start straight with the
  header.
- Color/transparency are set **in the RLE pixels** (palette in the stream, not
  a command).
- 64-byte `08 00 00 01 …` packets are RLE data (CNT=8, OP=01), not commands.

---

## 11. Commands `08`: brightness, rotation, keep-alive

16 bytes: `08 P1 P2 00…`. `0xFF` in a position = "do not change". Applied in
place, **without** causing a redraw.

| Action | P1 | P2 | Range |
|---|---|---|---|
| Brightness | `FF` | `bb` | `0x0A` (10) … `0x64` (100) |
| Rotation | `rr` | `FF` | 00=0°, 01=90°, 02=180°, 03=270° |

- `08 FF 64 …` — brightness 100; `08 01 FF …` — rotation 90°; `bb=0` turns
  the backlight off (the image is preserved).
- The brightness range is confirmed by the slider (smooth 0x61→0x0a, 0x0c→0x64).
- Rotation cycles fully 0↔1↔2↔3. **Rotation is persistent**: it is not reset
  by background/overlay loads or USB reconnection; it lives until power off.
- Brightness is **not** reset by a background load (keeps the last value).

---

## 12. Value encoding

| Value | Encoding |
|---|---|
| Brightness | u8, 10–100 (below 10 the screen is unreadable) |
| Rotation | u8: 00/01/02/03 = 0°/90°/180°/270° |
| JPEG size (CMD 05) | u32 **little-endian** |
| `.th` (header/table) | u32 **big-endian** |
| RLE CNT | u24 **little-endian** (all 24 bits are the counter) |
| Pixel | BGRA, 4 B: `B G R A`; `A=0` transparent, `A=255` opaque |

| Color | Bytes |
|---|---|
| transparent (clear) | `00 00 00 00` |
| opaque white | `FF FF FF FF` |
| opaque red | `00 00 FF FF` |
| opaque green | `00 FF 00 FF` |
| opaque blue | `FF 00 00 FF` |

---

## 13. Refresh period and timeout

The display **does not hold the image on its own** — the backlight turns off
after **~1 s** without commands. Any command resets the timer. The screen
content is **preserved** when the backlight goes off (until the next command).

| Keep-alive method | Packet | Size |
|---|---|---|
| Windows software | RLE overlay clear (§10.5), ~1×/s | 45 B |
| Driver (raw USB) | `08 FF 64` every 250–500 ms | 16 B |

45 B = begin (16) + header (16) + RLE (12) + terminator (1).

Recommendation: send a packet **at least once every 2 seconds**, ideally every
500 ms. During a theme flash a keep-alive is woven between frames.

---

## 14. Connecting on Linux

### 14.1 Discovery

The device is USB CDC ACM: `/dev/ttyACM*`, `lsusb` → `0483:5740`. The driver
uses libusb directly, bypassing the tty node.

### 14.2 udev rule (access without root)

```bash
# /etc/udev/rules.d/99-zalman-alpha2-ds.rules
SUBSYSTEM=="tty", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", ENV{ID_MM_DEVICE_IGNORE}="1", MODE="0666"
SUBSYSTEM=="usb", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", MODE="0666"

sudo udevadm control --reload-rules
sudo udevadm trigger
```

The first rule detaches the device from ModemManager (otherwise it may grab
the port), the second gives libusb access to the USB node.

### 14.3 Recovery after a hang

If the device stopped responding (e.g. the driver was killed mid-flash),
reset the USB port:

```bash
python3 -c "import usb; usb.core.find(idVendor=0x0483, idProduct=0x5740).reset()"
```

The driver does the same automatically (USB port reset + repeated handshake).

### 14.4 Why libusb and not a serial port

The device is USB CDC ACM, so the "serial" path (`/dev/ttyACM*` through
`cdc_acm`) goes over the same bulk endpoints `0x02`/`0x82` as libusb.
However, the firmware strictly requires byte-exact framing and control
transfers that a serial API does not provide:

- **CDC-init — raw control transfers.** The driver sends `SET_LINE_CODING`
  (7 exact bytes: 1 Mbit/s 8N1) and `SET_CONTROL_LINE_STATE` on interface 0.
  Without this the display returns `STATUS_INVALID_DEVICE_STATE` and ignores
  commands. A serial API sets the speed via termios and cannot control these
  bytes; 1 Mbit/s is also non-standard for tty.
- **One write = one bulk transfer, no coalescing.** Each command is exactly
  16 bytes in a single transfer. The serial layer buffers on its own: it may
  merge two messages or split one; the line discipline adds echo and `\n`→`\r\n`
  translation. The firmware rejects such framing.
- **USB port reset.** Recovery after a hang is a hardware USB port reset
  (re-enumeration), physically impossible through a COM port.
- **Timeout and per-transfer errors.** A transfer-cancelled signal is needed to
  tell that the device stopped consuming; tty gives only a generic "read
  timeout".
- **Direct interface/endpoint claim.** The driver selects interface 1 and
  endpoint `0x02` itself, without relying on the kernel's port setup. The
  `cdc_acm`/`usbser.sys` driver, moreover, hides the control interface.

That is why the driver uses libusb directly rather than a serial library.

---

## 15. Packet examples

### 15.1 Full handshake

```
H→D  01 48 57 43 58 2D 54 45 43 48 2D 56 52 46 59 30   VRFY0
H→D  01 48 57 43 58 2D 54 45 43 48 2D 56 52 46 59 31   VRFY1
H→D  01 11 22 33 44 44 55 66 FF 55 AA 59 12 34 56 78   token (valid example, §6.1)
D→H  48 57 43 58 2D 54 45 43 48 2D 33 32 30 78 33 32 30  "HWCX-TECH-320x320"
H→D  10 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00   ACK
```

Token example: base bytes `11 22 33` → `b[3]=0x44`, base `44 55 66` →
`b[7]=0xFF`, `b[9]=0xAA` → `b[8]=0x55`, sum of the first 10 bytes = `0xA7` →
`b[10]=0x59`; the remaining bytes are arbitrary.

### 15.2 Loading a background image (JPEG 2227 B)

```
H→D  00 ×16 × 4                           4× RLE clear
H→D  00 90 01 02 00 00 00 00 00 00 00 00  (part of each clear)
H→D  02 18 00 01 00 …                     START static
H→D  05 00 00 00 b3 08 00 00 00 …         SIZE (2227 = 0x08B3, LE)
H→D  <JPEG 2227 B, no padding>            body
H→D  00                                    terminator
H→D  06 00 00 00 00 …                     commit
H→D  08 FF 64 00 …                        keep-alive (brightness 100)
```

### 15.3 Overlay: layer clear (keep-alive)

```
H→D  00 × 16                              begin
H→D  07 03 00 00 0C 00 00 00 00 00 00 00 40 01 40 01   header, len=12
H→D  00 90 01 02 00 00 00 00 00 00 00 00  fill 102400 transparent + term
H→D  00                                    frame terminator
```

### 15.4 Commands `08`

```
H→D  08 FF 64 00 …   brightness 100%
H→D  08 01 FF 00 …   rotation 90°
```
