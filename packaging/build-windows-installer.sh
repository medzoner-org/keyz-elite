#!/bin/sh
# Builds the Windows installer from bin/keyz.exe and bin/keyz-desktop.exe.
set -eu

version=${1:-}
case "$version" in *[!0-9a-zA-Z.~]*) version= ;; esac
# Windows stores each number on 16 bits.
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(~[a-zA-Z0-9.]+)?$'; then
    echo 'Set VERSION, for example 0.11.0~dev1.' >&2
    exit 2
fi
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT

# The icon of the installer is the one of the program.
(cd "$tmp" && go run github.com/tc-hib/go-winres@v0.3.3 extract --dir "$tmp" "$root/bin/keyz-desktop.exe")
icon=$(find "$tmp" -name '*.ico')
name=$(printf 'keyz-elite-400_%s_setup.exe' "$version" | tr '~' .)
makensis -V2 -WX -INPUTCHARSET UTF8 "-DVERSION=$version" "-DFILE_VERSION=${version%%~*}.0" \
    "-DICON=$icon" "-DBIN=$root/bin" "-DOUTPUT=$root/bin/$name" "$root/packaging/windows/installer.nsi"
echo "bin/$name"
