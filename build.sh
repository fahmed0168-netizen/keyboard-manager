#!/bin/sh
# Builds KeyboardManager.exe and the release zip.
set -eu
cd "$(dirname "$0")"

VERSION="${1:-1.0.0}"
OUT=dist
rm -rf "$OUT"
mkdir -p "$OUT"

GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$OUT/KeyboardManager.exe" .

cp keyboard-manager.sample.json "$OUT/keyboard-manager.json"
cp RELEASE.txt "$OUT/README.txt"
(cd "$OUT" && zip -q -9 "KeyboardManager-$VERSION.zip" KeyboardManager.exe keyboard-manager.json README.txt)

sha256sum "$OUT/KeyboardManager.exe" "$OUT/KeyboardManager-$VERSION.zip"
ls -l "$OUT"
