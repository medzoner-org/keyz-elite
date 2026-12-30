package main

import (
	"log"
	"os"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/hidraw"
)

func newKeyboard() *Keyboard {
	readOnly()
	return &Keyboard{discover: hidraw.Discover, open: openKeyboard, recovery: recoveryPath, drawings: stateRoot}
}

// readOnly makes the interface hide the writes, which the macOS transport refuses anyway.
func readOnly() {
	if hidpolicy.Check(hidpolicy.Write) != nil {
		return // Already read-only, or off.
	}
	if err := os.Setenv(hidpolicy.Environment, "read-only"); err != nil {
		log.Fatalf("read-only mode: %v", err)
	}
}

func newFeatures() features {
	profiles := &LocalProfiles{library: desktopProfileLibrary}
	return features{bindings: []any{profiles}, startup: profiles.setDialogs, busy: func() bool { return false }}
}
