#!/bin/sh
# Usage: build-app.sh PROGRAM VERSION. Creates "bin/KEYZ Elite 400.app", on a Mac only.
set -eu
program=$1
version=${2:-0.0.0}
app="bin/KEYZ Elite 400.app"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$work/icon.iconset"
cp "$program" "$app/Contents/MacOS/keyz-desktop"
for size in 16 32 128 256; do
	sips -z $size $size cmd/desktop/icon.png --out "$work/icon.iconset/icon_${size}x$size.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/icon.icns" "$work/icon.iconset"
# Apple only accepts numbers here; the About screen shows the full version.
sed "s/@VERSION@/${version%%[!0-9.]*}/" packaging/macos/Info.plist >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
# "-" is a local signature, without an Apple account: macOS still asks before opening
# a downloaded copy.
codesign --force --sign - "$app"
codesign --verify --strict --verbose "$app"
