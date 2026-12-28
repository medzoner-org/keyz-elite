#!/bin/sh
set -eu
export LC_ALL=C
umask 077

[ "$#" -eq 2 ] || { printf 'Usage: %s MKSQUASHFS UNSQUASHFS\n' "$0" >&2; exit 2; }
packer=$(realpath -- "$1")
unpacker=$(realpath -- "$2")
repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

digest() {
    sha256sum < "$1" | cut -d ' ' -f 1
}

reject() {
    expected=$1
    shift
    if "$@" > "$tmp/log" 2>&1 || ! grep -Fq -- "$expected" "$tmp/log"; then
        cat "$tmp/log" >&2
        printf 'Expected rejection: %s\n' "$expected" >&2
        exit 1
    fi
}

# Isolated checkout and locally compiled fixtures only. The ELF with type-2
# magic below is not an AppImage runtime and must never be launched as one.
cd -- "$tmp"
mkdir bin packaging cmd frontend internal 'output dir'
cp -- "$repo/Makefile" "$repo/LICENSE" "$repo/README.md" .
cp -- "$repo/packaging/"build-appimage.sh "$repo/packaging/"keyz-elite-400.desktop "$repo/packaging/"keyz-elite-400.svg packaging/
printf '%s\n' 'int main(void) { return 0; }' | cc -x c - -o bin/keyz
printf '%s\n' 'int main(void) { return 42; }' | cc -x c - -o bin/keyz-desktop
cp -- bin/keyz fixture-elf
cp -- fixture-elf fixture-runtime
printf 'AI\002' | dd of=fixture-runtime bs=1 seek=8 conv=notrunc status=none

arch=$(uname -m)
output="$tmp/output dir"
version=0.0.0~test1
export VERSION="$version" APPIMAGE_OUTPUT="$output" APPIMAGE_RUNTIME="$tmp/fixture-runtime"
export APPIMAGE_MKSQUASHFS="$packer" APPIMAGE_MKSQUASHFS_SHA256="$(digest "$packer")"
builder=packaging/build-appimage.sh
pins=packaging/appimage-runtime.sha256
: > "$pins"
image="$output/keyz-elite-400_${version}_${arch}.AppImage"

appdir=$(sh "$builder" --stage-only "$version" "$output")
test "$(readlink -- "$appdir/.DirIcon")" = keyz-elite-400.svg
desktop-file-validate "$appdir/keyz-elite-400.desktop"
"$appdir/AppRun" --cli
rc=0
"$appdir/AppRun" || rc=$?
[ "$rc" -eq 42 ]
reject 'Sortie déjà présente' sh "$builder" --stage-only "$version" "$output"
reject 'Version invalide' sh "$builder" --stage-only '../bad' "$output"
reject 'approuvé' make appimage
test ! -e "$image"

# Only the disposable test manifest gets fixture digests.
pin() {
    printf '%s %s\n' "$arch" "$(digest "$1")" > "$pins"
}

pin fixture-runtime
cp -- "$pins" "$tmp/duplicate"
cat "$tmp/duplicate" >> "$pins"
reject 'liste invalide' make appimage
pin fixture-runtime
reject 'Somme SHA-256 incorrecte' env APPIMAGE_RUNTIME="$tmp/fixture-elf" make appimage
ln -s -- fixture-runtime fixture-link
reject 'symbolique' env APPIMAGE_RUNTIME="$tmp/fixture-link" make appimage
pin fixture-elf
reject 'type 2 requis' env APPIMAGE_RUNTIME="$tmp/fixture-elf" make appimage
cp -- fixture-runtime fixture-appended
printf 'hsqs' >> fixture-appended
pin fixture-appended
reject 'sans données ajoutées' env APPIMAGE_RUNTIME="$tmp/fixture-appended" make appimage
pin fixture-runtime
reject 'de 64 caractères' env APPIMAGE_MKSQUASHFS_SHA256=bad make appimage
reject 'Somme SHA-256 incorrecte' env APPIMAGE_MKSQUASHFS_SHA256="$(digest fixture-elf)" make appimage
test ! -e "$image"
ln -s -- nonexistent "$image"
reject 'Sortie déjà présente' make appimage
test "$(readlink -- "$image")" = nonexistent
rm -- "$image"

make appimage
test -x "$image"
offset=$(stat -c %s -- fixture-runtime)
cmp -n "$offset" -- fixture-runtime "$image"
timeout --kill-after=5s 120s "$unpacker" -processors 2 -offset "$offset" -d extracted "$image"
cmp -- bin/keyz extracted/usr/bin/keyz
cmp -- bin/keyz-desktop extracted/usr/bin/keyz-desktop
test -x extracted/AppRun
test -x extracted/usr/bin/keyz-desktop
test "$(readlink -- extracted/.DirIcon)" = keyz-elite-400.svg
desktop-file-validate extracted/usr/share/applications/keyz-elite-400.desktop
KEYZ_HID_MODE=off extracted/AppRun --cli
reject 'Sortie déjà présente' make appimage
test -z "$(find "$output" -maxdepth 1 -name '.keyz-appimage.*' -print)"
printf '%s\n' 'AppDir and AppImage assembly checks passed (fixture runtime only).'
