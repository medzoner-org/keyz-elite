#!/bin/sh
set -eu
export LC_ALL=C
PATH=/usr/bin:/bin
export PATH
umask 077

die() {
    printf '%s\n' "$*" >&2
    exit 1
}

usage() {
    die 'Usage : build-appimage.sh --stage-only VERSION DOSSIER
        build-appimage.sh --build VERSION DOSSIER RUNTIME MKSQUASHFS SHA256_MKSQUASHFS'
}

runtime_sha256() {
    # La liste versionnée est la frontière de confiance, pas le fichier fourni.
    awk -v arch="$1" '
        /^[[:space:]]*(#|$)/ { next }
        NF != 2 || $1 !~ /^(x86_64|aarch64)$/ ||
            length($2) != 64 || $2 !~ /^[0-9a-f]+$/ || seen[$1]++ {
            invalid = 1
            next
        }
        $1 == arch { digest = $2 }
        END {
            if (invalid || digest == "") exit 1
            print digest
        }
    ' "$repo/packaging/appimage-runtime.sha256"
}

elf_arch() {
    header=$(readelf -h -W -- "$1") || return 1
    printf '%s\n' "$header" | grep -Eq 'Class:[[:space:]]+ELF64$' || return 1
    printf '%s\n' "$header" | grep -Eq 'Data:.*little endian$' || return 1
    printf '%s\n' "$header" | grep -Eq 'Type:[[:space:]]+(EXEC|DYN)[[:space:]]' || return 1
    case "$(printf '%s\n' "$header" | sed -n 's/^[[:space:]]*Machine:[[:space:]]*//p')" in
        'Advanced Micro Devices X86-64') printf 'x86_64\n' ;;
        'AArch64') printf 'aarch64\n' ;;
        *) return 1 ;;
    esac
}

regular_file() {
    [ -f "$1" ] && [ ! -L "$1" ] && [ -r "$1" ] && [ -s "$1" ]
}

verified_copy() {
    regular_file "$1" || die "Fichier d’entrée absent, inutilisable ou symbolique : $1"
    case "$2" in
        *[!0-9a-f]*) die 'Somme SHA-256 attendue en hexadécimal minuscule.' ;;
    esac
    [ "${#2}" -eq 64 ] || die 'Somme SHA-256 attendue de 64 caractères.'
    install -m 600 -- "$1" "$3"
    sum=$(sha256sum < "$3")
    [ "${sum%% *}" = "$2" ] || die "Somme SHA-256 incorrecte : $1"
}

hex_bytes() {
    od -An -tx1 -j "$2" -N "$3" -- "$1" | tr -d ' \n'
}

case "${1:-}:$#" in
    --stage-only:3 | --build:6) ;;
    *) usage ;;
esac
mode=$1
version=$2
case "$version" in
    '' | *[!0-9a-zA-Z.+~]*) die 'Version invalide, par exemple 0.3.0~dev1.' ;;
esac
if [ "${#version}" -gt 64 ] ||
    ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(~[a-zA-Z0-9.+]+)?$'; then
    die 'Version invalide, par exemple 0.3.0~dev1.'
fi

[ "$(uname -s)" = Linux ] || die 'Assemblage réservé à Linux.'
repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
output=$(CDPATH= cd -- "$3" && pwd -P) || die 'Le dossier de sortie doit déjà exister.'
[ -w "$output" ] || die 'Le dossier de sortie doit être accessible en écriture.'
for source in "$repo/bin/keyz" "$repo/bin/keyz-desktop"; do
    regular_file "$source" && [ -x "$source" ] || die "Binaire exécutable requis : $source"
done

tmp=$(mktemp -d -- "$output/.keyz-appimage.XXXXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
stage="$tmp/AppDir"
install -d -m 755 -- \
    "$stage" "$stage/usr" "$stage/usr/bin" "$stage/usr/share" \
    "$stage/usr/share/applications" "$stage/usr/share/doc" \
    "$stage/usr/share/doc/keyz-elite-400"
install -m 755 -- "$repo/bin/keyz" "$repo/bin/keyz-desktop" "$stage/usr/bin/"
arch=$(elf_arch "$stage/usr/bin/keyz") || die 'CLI : ELF exécutable x86_64 ou aarch64 requis.'
desktop_arch=$(elf_arch "$stage/usr/bin/keyz-desktop") ||
    die 'Desktop : ELF exécutable x86_64 ou aarch64 requis.'
[ "$arch" = "$desktop_arch" ] || die 'Les deux binaires doivent avoir la même architecture.'

name="keyz-elite-400_${version}_${arch}"
suffix=AppImage
[ "$mode" != --stage-only ] || suffix=AppDir
destination="$output/$name.$suffix"
if [ -e "$destination" ] || [ -L "$destination" ]; then
    die "Sortie déjà présente : $destination"
fi

cat > "$stage/AppRun" <<'EOF'
#!/bin/sh
set -eu
appdir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
if [ "${1:-}" = --cli ]; then
    shift
    exec "$appdir/usr/bin/keyz" "$@"
fi
exec "$appdir/usr/bin/keyz-desktop" "$@"
EOF
chmod 755 -- "$stage/AppRun"

desktop="$stage/keyz-elite-400.desktop"
cat "$repo/packaging/keyz-elite-400.desktop" > "$desktop"
printf 'Icon=keyz-elite-400\n' >> "$desktop"
chmod 644 -- "$desktop"
install -m 644 -- "$desktop" "$stage/usr/share/applications/"
install -m 644 -- "$repo/LICENSE" "$repo/README.md" "$stage/usr/share/doc/keyz-elite-400/"
cat > "$stage/keyz-elite-400.svg" <<'EOF'
<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128">
  <rect x="8" y="30" width="112" height="68" rx="12" fill="#18181b"/>
  <path d="M25 51h8m12 0h8m12 0h8m12 0h18M25 64h8m12 0h8m12 0h8m12 0h18m-78 13h8m12 0h48m10 0h0"
        fill="none" stroke="#67e8f9" stroke-width="5" stroke-linecap="round"/>
</svg>
EOF
chmod 644 -- "$stage/keyz-elite-400.svg"
ln -s -- keyz-elite-400.svg "$stage/.DirIcon"

if [ "$mode" = --stage-only ]; then
    mv -T --no-clobber -- "$stage" "$destination"
    [ ! -e "$stage" ] || die "Sortie déjà présente : $destination"
    printf '%s\n' "$destination"
    exit 0
fi

runtime="$tmp/runtime"
packer="$tmp/mksquashfs"
runtime_digest=$(runtime_sha256 "$arch") ||
    die "Aucun runtime AppImage approuvé pour $arch ou liste invalide (packaging/appimage-runtime.sha256)."
verified_copy "$4" "$runtime_digest" "$runtime"
[ "$(hex_bytes "$runtime" 8 3)" = 414902 ] || die 'Runtime AppImage type 2 requis.'
runtime_arch=$(elf_arch "$runtime") || die 'Architecture du runtime non reconnue.'
[ "$arch" = "$runtime_arch" ] || die 'Architecture du runtime différente des binaires.'

# Type 2 : le runtime lit le SquashFS juste après la table des sections ELF.
# Refuser notamment une AppImage existante fournie à la place du runtime brut.
header=$(readelf -h -W -- "$runtime")
runtime_end=$(printf '%s\n' "$header" | awk -F: '
    /Start of section headers/ { offset = $2 + 0 }
    /Size of section headers/ { size = $2 + 0 }
    /Number of section headers/ { count = $2 + 0 }
    END { if (offset > 0 && size > 0 && count > 0) printf "%.0f\n", offset + size * count }
')
[ "$runtime_end" = "$(stat -c %s -- "$runtime")" ] || die 'Le runtime doit être un ELF type 2 brut, sans données ajoutées.'

verified_copy "$5" "$6" "$packer"
packer_arch=$(elf_arch "$packer") || die 'mksquashfs doit être un exécutable ELF local.'
[ "$packer_arch" = "$(uname -m)" ] || die 'mksquashfs doit être compatible avec l’hôte.'
chmod 700 -- "$packer"
payload="$tmp/payload.squashfs"
env -i PATH="$PATH" LC_ALL=C HOME="$tmp" TMPDIR="$tmp" \
    timeout --kill-after=5s 120s "$packer" "$stage" "$payload" \
    -noappend -all-root -no-xattrs -comp gzip -processors 2 -exit-on-error >&2
[ "$(hex_bytes "$payload" 0 4)" = 68737173 ] || die 'SquashFS non reconnu.'
artifact="$tmp/$name.AppImage"
cat -- "$runtime" "$payload" > "$artifact"
chmod 755 -- "$artifact"
ln -T -- "$artifact" "$destination" || die "Impossible de créer la sortie locale sans écraser : $destination"
printf '%s\n' "$destination"
