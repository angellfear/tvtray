#!/bin/sh
# Builds build/tvtray for Linux (Gio UI, X11 backend — pure Go, CGO not used).
# No build-time dependencies beyond Go 1.26+.
# Runtime deps of the X11 backend (user machine):
#   Debian/Ubuntu: sudo apt install libx11-6 libegl1
#   Fedora:        sudo dnf install libX11 mesa-libEGL
set -e
cd "$(dirname "$0")"
VERSION="${1:-0.0.0-dev}"
mkdir -p build
CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" -o build/tvtray .
ls -l build/tvtray
