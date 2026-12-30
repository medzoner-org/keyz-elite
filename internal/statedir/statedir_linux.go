package statedir

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Path returns the directory without creating it.
func Path() (string, error) {
	stateHome := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(stateHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		stateHome = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(stateHome, "keyz-elite-400"), nil
}

// RenameNew never replaces an existing file.
func RenameNew(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
