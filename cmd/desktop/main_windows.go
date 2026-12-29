package main

import (
	"context"
	"log"

	"keyz-elite-400/internal/hidraw"
)

func newKeyboard() *Keyboard {
	return &Keyboard{discover: hidraw.Discover, open: openKeyboard, recovery: recoveryPath, drawings: stateRoot}
}

func newFeatures() features {
	profiles := &LocalProfiles{library: desktopProfileLibrary}
	startup := func(ctx context.Context) {
		if err := guardFocus(); err != nil {
			log.Printf("no file dialogs, they could close the application: %v", err)
			return
		}
		profiles.setDialogs(ctx)
	}
	return features{bindings: []any{profiles}, startup: startup, busy: func() bool { return false }}
}
