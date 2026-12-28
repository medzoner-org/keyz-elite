package main

import (
	"keyz-elite-400/internal/hidraw"
	"keyz-elite-400/internal/receiver"
)

func newKeyboard() *Keyboard {
	return &Keyboard{
		discover: hidraw.Discover, open: openKeyboard, recovery: recoveryPath,
		drawings: stateRoot, readReceiver: receiver.ReadStatus,
	}
}

func newFeatures() features {
	games := newGames()
	profiles := &LocalProfiles{library: desktopProfileLibrary}
	return features{bindings: []any{profiles, games}, startup: profiles.setSaveDialog, busy: games.changing}
}
