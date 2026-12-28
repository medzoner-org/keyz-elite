package main

import (
	"context"

	"keyz-elite-400/internal/hidraw"
)

func newKeyboard() *Keyboard {
	return &Keyboard{discover: hidraw.Discover, open: openKeyboard, recovery: recoveryPath}
}

func newFeatures() features {
	return features{startup: func(context.Context) {}, busy: func() bool { return false }}
}
