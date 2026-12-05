#!/bin/sh
# Same as build.ps1, for Linux/macOS/WSL (cross-compiles the Windows exe). Needs Go and Python 3.
set -e
cd "$(dirname "$0")"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/Trunnion.exe .
python3 tools/make_web.py
echo "dist/Trunnion.exe built"
