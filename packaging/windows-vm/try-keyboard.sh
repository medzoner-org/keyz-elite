#!/bin/bash
# Lends the keyboard to Windows, waits for the end of the trial, then takes it back.
set -u
cd "$(dirname "$0")" || exit 1
shared=../../bin/windows
result=$shared/result.txt
compose=(docker compose -f compose.yaml -f compose.keyboard.yaml)

exec 9>../../bin/windows.lock || exit 1
flock -n 9 || { echo "A trial is already running."; exit 1; }

ports=()
for device in /sys/bus/usb/devices/*; do
  [ "$(cat "$device/idVendor" 2>/dev/null):$(cat "$device/idProduct" 2>/dev/null)" = 258a:019d ] && ports+=("$(basename "$device")")
done
[ ${#ports[@]} -eq 1 ] || { echo "${#ports[@]} wired keyboards found, exactly one is needed."; exit 1; }
case "${ports[0]}" in *.*) echo "The keyboard is behind a hub (${ports[0]}): plug it directly into the computer."; exit 1 ;; esac
if pgrep -x keyz-desktop >/dev/null; then echo "Close the KEYZ app first."; exit 1; fi

games=$(systemctl --user is-active keyz-games.service)
finish() {
  status=$?
  trap - EXIT
  trap '' INT TERM HUP # Nothing may interrupt the return of the keyboard.
  echo "Stopping Windows, the keyboard comes back (2 minutes at most)..."
  if ! timeout -k 10 180 "${compose[@]}" stop; then
    echo "WINDOWS IS STILL RUNNING and may hold the keyboard. Run: docker kill keyz-windows"
    status=1
  fi
  if [ "$games" = active ] && ! timeout -k 10 30 systemctl --user start keyz-games.service; then
    echo "Game lighting did not restart. Run: systemctl --user start keyz-games"
    status=1
  fi
  if [ "$status" -ne 0 ]; then
    echo "The lighting may not be restored. To restore it by hand, see docs/windows.md."
  fi
  echo "If the keyboard does not answer, unplug it and plug it back."
  exit "$status"
}
trap finish EXIT
trap 'exit 1' INT TERM HUP
rm -f "$result" || exit 1
# before.json must only ever belong to this trial.
if [ -e "$shared/before.json" ]; then mv -f "$shared/before.json" "$shared/previous-before.json" || exit 1; fi
if [ "$games" = active ]; then timeout -k 10 30 systemctl --user stop keyz-games.service || exit 1; fi
echo "Windows restarts with the keyboard. Go on with the mouse: http://127.0.0.1:8006"
timeout -k 10 300 "${compose[@]}" up -d || exit 1
echo "In Windows, open the Shared folder and double-click try.bat (2 hours at most)."
for _ in $(seq 3600); do
  if tail -n 1 "$result" 2>/dev/null | grep -q '^END'; then
    grep -q '^FAILED' "$result" || { echo "Trial finished: bin/windows/result.txt"; exit 0; }
    echo "A step failed: see bin/windows/result.txt"
    exit 1
  fi
  sleep 2
done
echo "No result received."
exit 1
