package main

import "keyz-elite-400/internal/hidraw"

func newKeyboard() *Keyboard {
	return &Keyboard{discover: hidraw.Discover, open: openKeyboard, recovery: recoveryPath}
}

func newFeatures() features {
	profiles := &LocalProfiles{library: desktopProfileLibrary}
	return features{bindings: []any{profiles}, startup: profiles.setSaveDialog, busy: func() bool { return false }}
}
