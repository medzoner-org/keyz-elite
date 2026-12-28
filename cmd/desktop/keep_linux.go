package main

import (
	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/gamelight"
)

// releaseGame lets a running game keep the user's choice when it closes.
func releaseGame(dir, path string, setAside func() error) error {
	return gamelight.Release(dir, path, setAside)
}

// renameNew never replaces an existing file.
func renameNew(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
