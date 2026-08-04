#!/bin/bash
set -euo pipefail

BIN="/usr/local/bin/zalman-alpha2-ds"
SERVICE="/etc/systemd/system/zalman-alpha2-ds.service"
UDEV="/etc/udev/rules.d/99-zalman-alpha2-ds.rules"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Go is often installed in a location that is only on the invoking user's
# PATH (e.g. /usr/local/go/bin added in ~/.profile), not on root's PATH.
# Reuse the invoking user's login PATH so the build can find `go`.
if [ -n "${SUDO_USER:-}" ]; then
    export PATH="$(sudo -u "$SUDO_USER" bash -lc 'printf %s "$PATH"' 2>/dev/null)"
fi
# Fallback for the common Go tarball location.
case ":$PATH:" in
    *:/usr/local/go/bin:*) ;;
    *) export PATH="/usr/local/go/bin:$PATH" ;;
esac

uninstall() {
    echo "==> stopping and disabling service..."
    systemctl stop zalman-alpha2-ds 2>/dev/null || true
    systemctl disable zalman-alpha2-ds 2>/dev/null || true

    echo "==> removing files..."
    rm -f "$BIN"
    rm -f "$SERVICE"
    rm -f "$UDEV"
    systemctl daemon-reload
    udevadm control --reload-rules
    udevadm trigger
    echo "==> done"
    exit 0
}

if [ "${1:-}" = "uninstall" ]; then
    uninstall
fi

if [ "$(id -u)" -ne 0 ]; then
    echo "error: run as root (sudo ./install.sh)" >&2
    exit 1
fi

if [ ! -x "$SCRIPT_DIR/zalman-alpha2-ds" ]; then
    echo "==> building..."
    make -C "$SCRIPT_DIR" build
else
    echo "==> binary already present, skipping build (run 'make clean' to rebuild)"
fi

echo "==> installing binary..."
install -Dm755 "$SCRIPT_DIR/zalman-alpha2-ds" "$BIN"

echo "==> installing udev rule..."
install -Dm644 "$SCRIPT_DIR/99-zalman-alpha2-ds.rules" "$UDEV"
udevadm control --reload-rules
udevadm trigger

echo "==> installing service..."
install -Dm644 "$SCRIPT_DIR/zalman-alpha2-ds.service" "$SERVICE"
systemctl daemon-reload
systemctl enable --now zalman-alpha2-ds

echo "==> done"
systemctl status zalman-alpha2-ds --no-pager
