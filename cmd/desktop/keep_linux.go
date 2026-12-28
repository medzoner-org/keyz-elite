package main

import (
	"keyz-elite-400/internal/gamelight"
)

// releaseGame lets a running game keep the user's choice when it closes.
func releaseGame(dir, path string, setAside func() error) error {
	return gamelight.Release(dir, path, setAside)
}
