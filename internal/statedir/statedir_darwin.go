package statedir

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Path returns the directory without creating it.
func Path() (string, error) {
	support, err := os.UserConfigDir() // ~/Library/Application Support
	if err != nil {
		return "", err
	}
	return filepath.Join(support, "keyz-elite-400"), nil
}

// RenameNew never replaces an existing file.
func RenameNew(from, to string) error { return unix.RenamexNp(from, to, unix.RENAME_EXCL) }
