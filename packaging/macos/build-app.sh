#!/bin/sh
# Usage: build-app.sh VERSION, on a Mac only. Packs bin/keyz-desktop-macos and
# bin/keyz-macos as "bin/macos/KEYZ Elite 400.app", then as a zip with its checksum.
set -eu
version=${1:-0.0.0}
out=bin/macos
app="$out/KEYZ Elite 400.app"
name="keyz-elite-400_$(printf %s "$version" | tr '~' .)_macos_arm64.zip"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

rm -rf "$out"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$work/icon.iconset"
cp bin/keyz-desktop-macos "$app/Contents/MacOS/keyz-desktop"
cp bin/keyz-macos "$app/Contents/MacOS/keyz"
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
for size in 16 32 128 256; do
	sips -z $size $size cmd/desktop/icon.png --out "$work/icon.iconset/icon_${size}x$size.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/icon.icns" "$work/icon.iconset"
# Apple only accepts numbers here; the About screen shows the full version.
sed "s/@VERSION@/${version%%[!0-9.]*}/" packaging/macos/Info.plist >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
# "-" is a local signature, without an Apple account: macOS still asks before opening
# a downloaded copy.
codesign --force --sign - "$app/Contents/MacOS/keyz"
codesign --force --sign - "$app"
codesign --verify --deep --strict --verbose "$app"
ditto -c -k --keepParent "$app" "$out/$name"
(cd "$out" && shasum -a 256 "$name" >"$name.sha256")
echo "$out/$name"
