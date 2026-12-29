#!/bin/bash
# Lends the keyboard to Windows, waits for the end of the trial, then takes it back.
set -u
cd "$(dirname "$0")" || exit 1
result=../../bin/windows/result.txt
compose=(docker compose -f compose.yaml -f compose.keyboard.yaml)

port=
for device in /sys/bus/usb/devices/*; do
  [ "$(cat "$device/idVendor" 2>/dev/null):$(cat "$device/idProduct" 2>/dev/null)" = 258a:019d ] && port=$(basename "$device")
done
[ -n "$port" ] || { echo "No wired keyboard found."; exit 1; }
case "$port" in *.*) echo "The keyboard is behind a hub ($port): plug it directly into the computer."; exit 1 ;; esac
if pgrep -x keyz-desktop >/dev/null; then echo "Close the KEYZ app first."; exit 1; fi

games=$(systemctl --user is-active keyz-games.service)
finish() {
  trap - EXIT INT TERM HUP
  echo "Stopping Windows, the keyboard comes back (2 minutes at most)..."
  "${compose[@]}" stop
  [ "$games" = active ] && systemctl --user start keyz-games.service
  echo "Done. If the keyboard does not answer, unplug it and plug it back."
}
trap finish EXIT
trap 'exit 1' INT TERM HUP
rm -f "$result"
[ "$games" = active ] && systemctl --user stop keyz-games.service
echo "Windows restarts with the keyboard. Go on with the mouse: http://127.0.0.1:8006"
"${compose[@]}" up -d || exit 1
echo "In Windows, open the Shared folder and double-click try.bat (2 hours at most)."
for _ in $(seq 3600); do
  if grep -q '^END' "$result" 2>/dev/null; then
    echo "Result received: bin/windows/result.txt"
    exit 0
  fi
  sleep 2
done
echo "No result received."
exit 1
