#!/bin/sh
set -efu

[ "$#" -eq 3 ]
candidate=$(realpath -- "$1")
version=$2
mode=$3
test "$(dpkg-deb --field "$candidate" Version)" = "$version"

container=
baseline=
tmp=$(mktemp -d)
cleanup() {
    [ -z "$container" ] || docker rm --force "$container" >/dev/null
    rm -rf -- "$tmp"
}
trap cleanup EXIT

case "$mode" in
    fresh) ;;
    upgrade)
        tags=$(gh release list --repo "$GITHUB_REPOSITORY" --exclude-drafts \
            --exclude-pre-releases --limit 10 --json tagName --jq '.[].tagName')
        previous=
        for tag in $tags; do
            if printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' &&
                dpkg --compare-versions "${tag#v}" lt "$version"; then
                previous=$tag
                break
            fi
        done
        if [ -z "$previous" ]; then
            echo "No earlier stable release: upgrade test skipped."
            exit 0
        fi
        asset="keyz-elite-400_${previous#v}_amd64.deb"
        gh release download "$previous" --repo "$GITHUB_REPOSITORY" \
            --pattern "$asset" --pattern SHA256SUMS --dir "$tmp"
        (
            cd "$tmp"
            test "$(cut -c 67- SHA256SUMS)" = "$asset"
            sha256sum --strict -c SHA256SUMS
        )
        baseline="$tmp/$asset"
        dpkg --compare-versions "$(dpkg-deb --field "$baseline" Version)" lt "$version"
        ;;
    *) printf 'Unknown installation mode: %s\n' "$mode" >&2; exit 2 ;;
esac

# Copy the packages: a remote Docker daemon cannot bind-mount local files.
container=$(docker create \
    ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09 \
    sh -ec '
        export DEBIAN_FRONTEND=noninteractive
        apt-get update -qq
        if [ -f /tmp/previous.deb ]; then
            apt-get install -y --no-install-recommends /tmp/previous.deb
            test "$(dpkg-query -W keyz-elite-400 | cut -f2)" != "$1"
        fi
        apt-get install -y --no-install-recommends /tmp/keyz.deb xvfb xauth
        test "$(dpkg-query -W keyz-elite-400 | cut -f2)" = "$1"
        test -f /usr/lib/systemd/user/keyz-games.service
        test -z "$(find /etc/systemd/user -name keyz-games.service 2>/dev/null)"
        useradd --create-home keyz-smoke
        runuser -u keyz-smoke -- env KEYZ_HID_MODE=off keyz diagnose | grep -q "\"hid\":\"disabled\""
        runuser -u keyz-smoke -- sh -c "
            KEYZ_HID_MODE=off xvfb-run -a timeout 8s keyz-desktop
            test \$? -eq 124
        "
        apt-get purge -y keyz-elite-400
        test ! -e /usr/bin/keyz
        test ! -e /usr/lib/systemd/user/keyz-games.service
        test ! -e /usr/bin/keyz-desktop
    ' sh "$version")
docker cp "$candidate" "$container:/tmp/keyz.deb"
[ -z "$baseline" ] || docker cp "$baseline" "$container:/tmp/previous.deb"
docker start --attach "$container"
