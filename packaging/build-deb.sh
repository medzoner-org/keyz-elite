#!/bin/sh
set -eu
export LC_ALL=C

version=${1:-}
case "$version" in
    *[!0-9a-zA-Z.+~]*) printf 'Version Debian invalide.\n' >&2; exit 2 ;;
esac
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(~[a-zA-Z0-9.+]+)?$'; then
    printf 'Fournir VERSION, par exemple 0.3.0~dev1.\n' >&2
    exit 2
fi

case "$(go env GOARCH)" in
    amd64) arch=amd64 ;;
    arm64) arch=arm64 ;;
    *) printf 'Architecture non prise en charge.\n' >&2; exit 2 ;;
esac
if [ "$(go env GOOS)" != linux ]; then
    printf 'La cible Debian doit être compilée pour Linux.\n' >&2
    exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
umask 022
stage="$tmp/package"
mkdir "$stage"

readelf --version-info --wide bin/keyz-desktop > "$tmp/elf-versions"
glibc=$(grep -oE 'GLIBC_[0-9]+(\.[0-9]+)+' "$tmp/elf-versions" | cut -d_ -f2 | sort -Vu | tail -n 1)
if [ -z "$glibc" ]; then
    printf 'Version glibc requise par le desktop non déterminée.\n' >&2
    exit 2
fi

install -Dm755 bin/keyz "$stage/usr/bin/keyz"
install -Dm755 bin/keyz-desktop "$stage/usr/bin/keyz-desktop"
strip --strip-unneeded "$stage/usr/bin/keyz" "$stage/usr/bin/keyz-desktop"
install -Dm644 packaging/keyz-elite-400.desktop "$stage/usr/share/applications/keyz-elite-400.desktop"
install -Dm644 packaging/keyz-elite-400.svg "$stage/usr/share/icons/hicolor/scalable/apps/keyz-elite-400.svg"
install -Dm644 packaging/70-keyz-elite-400.rules "$stage/usr/share/keyz-elite-400/70-keyz-elite-400.rules"
install -Dm644 packaging/keyz-games.service "$stage/usr/lib/systemd/user/keyz-games.service"
doc="$stage/usr/share/doc/keyz-elite-400"
install -Dm644 packaging/debian-copyright "$doc/copyright"
install -Dm644 README.md "$doc/README.md"
install -Dm644 README.fr.md "$doc/README.fr.md"
install -Dm644 ROADMAP.md "$doc/ROADMAP.md"
cp -R docs "$doc/docs"
mkdir "$stage/DEBIAN"

maintainer='KEYZ Elite 400 contributors <11559347+Medzoner@users.noreply.github.com>'
epoch=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}
case "$epoch" in
    '' | *[!0-9]*) printf 'SOURCE_DATE_EPOCH invalide.\n' >&2; exit 2 ;;
esac
export SOURCE_DATE_EPOCH="$epoch"
date=$(date -u -d "@$epoch" -R)
printf 'keyz-elite-400 (%s) unstable; urgency=medium\n\n  * Build the upstream Linux configurator.\n\n -- %s  %s\n' \
    "$version" "$maintainer" "$date" | gzip -n -9 > "$doc/changelog.gz"

printf '%s\n' \
    'Package: keyz-elite-400' \
    "Version: $version" \
    'Section: utils' \
    'Priority: optional' \
    "Architecture: $arch" \
    "Maintainer: $maintainer" \
    "Depends: libc6 (>= $glibc), libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0" \
    'Description: Unofficial wired KEYZ Elite 400 RGB configurator' \
    ' Includes a command-line client and a GTK/WebKit desktop application.' \
    > "$stage/DEBIAN/control"

# A setgid build directory passes its bit on; dpkg-deb rejects it.
chmod -R g-s "$stage"
dpkg-deb --root-owner-group --build "$stage" "bin/keyz-elite-400_${version}_${arch}.deb"
