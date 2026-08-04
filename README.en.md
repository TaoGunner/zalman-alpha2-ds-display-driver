# Zalman Alpha 2 DS — Linux Driver

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/Linux-333?logo=linux&logoColor=white)]()
[![USB](https://img.shields.io/badge/USB-0483%3A5740-blue)]()
[![Interface](https://img.shields.io/badge/Interface-CDC%20ACM%20%2F%20libusb-blueviolet)]()
[![License](https://img.shields.io/badge/License-WTFPL-orange)](LICENSE)

> [Русская версия](README.md)

Driver for the built-in USB display of the **Zalman Alpha 2 DS** (OEM controller
HWCX-TECH): a 320×320 color panel on the water-cooling pump. Supports loading
background images (JPEG), `.th` themes, an RLE overlay for system information,
brightness and rotation.

<p align="center">
  <img src="docs/images/zalman-waterblock.png" alt="Zalman Alpha 2 DS"><br>
  <em>The Zalman Alpha 2 DS water-cooling pump with the built-in display.</em>
</p>

<p align="center">
  <img src="docs/images/display-status.png" alt="Status frame on the display"><br>
  <em>Example RLE overlay: label+bar rows (HeatColor) and the CPU/GPU names.</em>
</p>

## Features

- **Handshake** — full USB initialization (CDC-init → VRFY → token → ACK)
- **Background** — static JPEG, live stream, `.th` theme flashing into flash
- **Overlay** — RLE frames on top of the background (full/incremental, BGRA)
- **Brightness & rotation** — commands `08`, rotation is persistent
- **Keep-alive** — the backlight does not dim (the port goes quiet ~1 s — the
  panel blinks off)
- **Hot-plug** — waits for the device, automatic reconnect on USB unplug
  (backoff 1 s → 30 s)
- **Graceful shutdown** — clean exit on SIGINT/SIGTERM
- **Auto-recovery** — USB port reset + handshake retry if the device sticks
- **systemd service** — auto-start at boot

## Device

| Parameter | Value |
|-----------|-------|
| Type | full-color IPS, 320×320, BGRA pixel (32 bit) |
| Interface | USB 2.0 Full-Speed, CDC ACM class (Virtual COM Port) |
| VID:PID | `0483:5740` (STMicroelectronics) |
| Endpoints | bulk OUT `0x02`, bulk IN `0x82`, INT IN `0x81` |
| Layers | JPEG background + RLE overlay (alpha compositing) |

Protocol documentation:
- [ZALMAN_ALPHA2_DS_PROTOCOL_RU.md](docs/ZALMAN_ALPHA2_DS_PROTOCOL_RU.md)
- [ZALMAN_ALPHA2_DS_PROTOCOL_EN.md](docs/ZALMAN_ALPHA2_DS_PROTOCOL_EN.md)

## Requirements

| Component | Requirement |
|-----------|-------------|
| **Go** | >= 1.26 (per go.mod) |
| **OS** | Linux (libusb, udev) |
| **Build** | `gcc`, `pkg-config`, `libusb-1.0-0-dev` (cgo/gousb) |
| **Runtime** | `libusb-1.0-0` (dynamic linking, mandatory) |
| **Display** | connected over USB, visible as `0483:5740` |
| **GPU (NVML)** | `libnvidia-ml.so.1` (part of the NVIDIA driver), loaded via dlopen — only needed for full GPU data |

### Runtime dependencies

- **`libusb-1.0.so.0`** — the binary links against it dynamically (see `ldd`);
  it will not start without it. Installed by the `libusb-1.0-0` package;
  `libudev.so.1` (device discovery) is pulled in as its dependency.
- **`libnvidia-ml.so.1`** — only needed for full NVIDIA GPU data (temperature /
  fan speed / memory) via NVML. Loaded with `dlopen` at runtime, so it adds no
  build requirements (no driver headers needed). If the library is missing,
  `pkg/sensor` silently falls back to hwmon (amdgpu/nvidia/nouveau/radeon):
  only the GPU temperature is shown.

## Quick start

```bash
# 1. Build
make build

# 2. Run (works without root: see the udev rule below)
./zalman-alpha2-ds
```

Binary: `./zalman-alpha2-ds`

### Docker build

```bash
make docker-build
```

Builds the binary in a container (`golang:1.26`, `libusb-1.0-0-dev`) and
extracts it to `./zalman-alpha2-ds` — no Go needed on the machine. Then install
as usual:

```bash
sudo ./install.sh
```

(the script skips the build if the binary already exists).

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-interval` | `1s` | overlay update period |
| `-brightness` | `100` | brightness, 10–100 (below 10 the panel is unreadable; the value is clamped) |
| `-rotation` | `0` | rotation, degrees (0, 90, 180, 270) |

## Install as a service

```bash
sudo make install
```

Or manually:

```bash
sudo ./install.sh
```

The script:
1. Builds the binary
2. Copies it to `/usr/local/bin/zalman-alpha2-ds`
3. Installs the udev rule `99-zalman-alpha2-ds.rules` (device access without
   root, unbinding from ModemManager)
4. Installs and starts the systemd service `zalman-alpha2-ds.service`

### Uninstall

```bash
sudo make uninstall
```

or

```bash
sudo ./install.sh uninstall
```

### Managing the service

```bash
systemctl status zalman-alpha2-ds
systemctl restart zalman-alpha2-ds
systemctl stop zalman-alpha2-ds
journalctl -u zalman-alpha2-ds -f    # logs
```

## udev rule (manual)

If you do not use `make install`:

```bash
# /etc/udev/rules.d/99-zalman-alpha2-ds.rules
SUBSYSTEM=="tty", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", ENV{ID_MM_DEVICE_IGNORE}="1", MODE="0666"
SUBSYSTEM=="usb", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", MODE="0666"

sudo udevadm control --reload-rules
sudo udevadm trigger
```

The first rule unbinds the device from ModemManager, the second gives libusb
access to the USB node without root.

## Makefile — all commands

| Command | Description |
|---------|-------------|
| `make` | Show help |
| `make build` | Build the binary |
| `make run` | Build and run |
| `make test` | Run tests |
| `make vet` | Go vet — static check |
| `make fmt` | gofmt — format code |
| `make tidy` | go mod tidy — prune dependencies |
| `make docker-build` | Build the binary in Docker |
| `make install` | Install as a systemd service (sudo) |
| `make uninstall` | Remove the service and files (sudo) |
| `make clean` | Remove the binary |

## Structure

```
zalman-alpha2-ds-display-driver/
├── main.go                   — main loop, graceful shutdown, hot-plug + backoff
├── pkg/
│   ├── display/              — display driver HWCX-TECH 320×320 (libusb/gousb)
│   │   ├── handshake.go      — CDC-init, token, ACK, auto-recovery
│   │   ├── background.go     — background: static / stream / theme, keep-alive
│   │   ├── overlay.go        — RLE overlay: Set/Update/Clear
│   │   ├── command.go        — CMD 08: brightness / rotation
│   │   └── display.go        — Display interface, types
│   ├── theme/                — .th format: Pack/Parse (magic/trailer/table)
│   ├── sensor/               — sensors: CPU (thermal_zone/hwmon), GPU (NVML + hwmon fallback), RAM, DISK
│   ├── status/               — rendering: Snapshot → rows with bars → RLE
│   ├── canvas/               — 320×320 pixel canvas + text, bars (HeatColor)
│   ├── rle/                  — image → RLE stream encoding
│   └── assets/               — embedded backgrounds (JPEG) and cat.th theme
├── docs/
│   ├── ZALMAN_ALPHA2_DS_PROTOCOL_RU.md
│   ├── ZALMAN_ALPHA2_DS_PROTOCOL_EN.md
│   └── images/               — status frame screenshots (display-status.png)
├── main_test.go               — tests for run()/reconnect on a fake Display
├── 99-zalman-alpha2-ds.rules — udev rule
├── zalman-alpha2-ds.service  — systemd unit
├── install.sh                — install script (udev + systemd)
├── Dockerfile                — build the binary in a container (libusb)
├── Makefile
├── go.mod
├── LICENSE
└── README.md
```

## Tests

```bash
make test
```

- `pkg/display` — live tests against a connected device: handshake, background,
  theme, overlay, commands (USB node access required, see the udev rule)
- `pkg/sensor` — discovery of `x86_pkg_temp` / hwmon CPU, GPU and the max
  temperature across several cards
- `pkg/theme` — `.th` packing/unpacking, magic/trailer checksums

## How it works

1. **Handshake** — finds the device by VID:PID `0483:5740`, switches the port to
   1 Mbit/s (SET_LINE_CODING/SET_CONTROL_LINE_STATE), sends VRFY0/VRFY1, a
   token with checksum bytes and ACK. If the device stops responding — USB port
   reset and re-initialization.

2. **Setup** — brightness, rotation (persistent), a black background for the
   overlay layer.

3. **Keep-alive** — every 500 ms a brightness command `08 FF <level>` is sent
   (default `0x64` = 100; the level from `-brightness` is preserved), otherwise
   the backlight turns off in ~1 s.

4. **Overlay** — every `-interval` seconds (default 1 s) `render()` reads the
   sensors (CPU temp/load/model, RAM, DISK, GPU temp/fan/memory) into a
   `status.Snapshot`, draws label+bar rows (heat color) on the canvas and sends
   the frame via `SetOverlay`. A missing sensor simply means no row (an
   hwmon-GPU shows temperature only).

5. **Hot-plug** — on a write error (USB unplug) — reconnect with exponential
   backoff (1 s → 30 s); SIGINT/SIGTERM exit the process cleanly.

6. **Logs** — `log/slog` to stderr, picked up by `journalctl`.

## License

WTFPL — do whatever you want with this code. [LICENSE](LICENSE)
