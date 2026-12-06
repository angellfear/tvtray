#!/bin/sh
# Builds build/tvtray for Linux: the Gio UI on its X11 backend with EGL (OpenGL ES).
# Gio's X11 and EGL code is C, so building needs a C compiler, pkg-config and the
# development headers. The binary itself needs only the ordinary runtime libraries.
# Build-time dependencies:
#   Debian/Ubuntu: sudo apt install gcc pkg-config libx11-dev libx11-xcb-dev libxcb1-dev libxkbcommon-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev libegl1-mesa-dev
#   Fedora:        sudo dnf install gcc pkgconf-pkg-config libX11-devel libxcb-devel libxkbcommon-devel libxkbcommon-x11-devel libXcursor-devel libXfixes-devel mesa-libEGL-devel
# Runtime dependencies (user machine):
#   Debian/Ubuntu: sudo apt install libx11-6 libx11-xcb1 libxcursor1 libxfixes3 libxkbcommon0 libxkbcommon-x11-0 libegl1 libgles2
#   Fedora:        sudo dnf install libX11 libXcursor libXfixes libxkbcommon libxkbcommon-x11 mesa-libEGL mesa-libGLES
set -e
cd "$(dirname "$0")"
VERSION="${1:-0.0.0-dev}"
CC="${CC:-cc}"   # may carry flags ("zig cc -target …")
if ! command -v "${CC%% *}" >/dev/null 2>&1; then
  echo "No C compiler ($CC): install gcc (see the apt/dnf line at the top of build.sh)" >&2
  exit 1
fi
if ! pkg-config --exists x11 xkbcommon xkbcommon-x11 x11-xcb xcursor xfixes egl; then
  echo "Missing the X11/EGL development headers (see the apt/dnf line at the top of build.sh)" >&2
  exit 1
fi
mkdir -p build
CGO_ENABLED=1 go build -trimpath -tags "nowayland,novulkan" \
  -ldflags "-s -w -X main.version=$VERSION" -o build/tvtray .
ls -l build/tvtray
