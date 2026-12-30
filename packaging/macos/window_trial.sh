#!/bin/sh
# Usage: window_trial.sh APP IMAGE. Opens the application without a keyboard, takes a
# picture of the screen, then checks that it closes by itself on SIGTERM.
set -eu
program="$1/Contents/MacOS/keyz-desktop"
work=$(mktemp -d)
pid=
trap '[ -z "$pid" ] || kill -9 "$pid" 2>/dev/null || true; rm -rf "$work"' EXIT
"$program" &
pid=$!

cat >"$work/windows.swift" <<'S'
import CoreGraphics
import Foundation
let pid = Int(CommandLine.arguments[1])!
let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] ?? []
let found = windows.contains { window in
    let bounds = window[kCGWindowBounds as String] as? [String: Double] ?? [:]
    return window[kCGWindowOwnerPID as String] as? Int == pid
        && window[kCGWindowLayer as String] as? Int == 0 && bounds["Width"] ?? 0 >= 480
}
exit(found ? 0 : 1)
S
swiftc -o "$work/windows" "$work/windows.swift"
tries=0
until "$work/windows" $pid; do
	tries=$((tries + 1))
	if [ $tries -ge 30 ] || ! kill -0 $pid; then echo "the window did not open" >&2; exit 1; fi
	sleep 1
done
sleep 5
kill -0 $pid || { echo "the application stopped" >&2; exit 1; }
screencapture -x "$2"
kill -TERM $pid
tries=0
while kill -0 $pid 2>/dev/null; do
	tries=$((tries + 1))
	if [ $tries -ge 10 ]; then echo "the application did not close" >&2; exit 1; fi
	sleep 1
done
wait $pid || { echo "the application failed while closing" >&2; exit 1; }
