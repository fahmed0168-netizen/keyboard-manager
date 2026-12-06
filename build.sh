#!/bin/sh
# Builds KeyboardManager.exe and the release zip.
set -eu
cd "$(dirname "$0")"

VERSION="${1:-1.0.1}"
OUT=dist
rm -rf "$OUT"
mkdir -p "$OUT"

GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$OUT/KeyboardManager.exe" .

# No settings file goes in the zip on purpose: the program creates its own on
# first run, so a fresh extract remaps nothing and an upgrade leaves the user's
# existing keyboard-manager.json untouched.
cp examples.json "$OUT/examples.json"
cp RELEASE.txt "$OUT/README.txt"
(cd "$OUT" && zip -q -9 "KeyboardManager-$VERSION.zip" KeyboardManager.exe examples.json README.txt)

sha256sum "$OUT/KeyboardManager.exe" "$OUT/KeyboardManager-$VERSION.zip"
ls -l "$OUT"
