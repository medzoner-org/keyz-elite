// Package statedir locates the private application state directory.
package statedir

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// RecoveryBackupName holds the lighting to restore after an unresolved change.
// No other change may start while it exists.
const RecoveryBackupName = "recovery-backup.json"

// RecoveryNames also covers the name used by earlier preview builds.
func RecoveryNames() []string { return []string{RecoveryBackupName, "preview-backup.json"} }

// RecoveryPending counts a file which cannot be checked as pending.
func RecoveryPending(dir string) bool {
	return slices.ContainsFunc(RecoveryNames(), func(name string) bool {
		_, err := os.Lstat(filepath.Join(dir, name))
		return !errors.Is(err, os.ErrNotExist)
	})
}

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

// Open creates the directory if needed and checks that it is private to the
// current user.
func Open() (string, os.FileInfo, error) {
	dir, err := Path()
	if err != nil {
		return "", nil, err
	}
	if err := EnsureTree(dir); err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", nil, err
	}
	if !Private(info) {
		return "", nil, errors.New("a private application state directory owned by the user is required")
	}
	return dir, info, nil
}

// Private reports whether info is a directory only its owner can access.
func Private(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.IsDir() && info.Mode().Perm()&0o077 == 0 && stat.Uid == uint32(os.Geteuid())
}

// EnsureTree persists newly created directory entries, not just files
// subsequently created inside them.
func EnsureTree(dir string) error {
	parent := filepath.Dir(dir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) || parent == dir {
			return err
		}
		if err := EnsureTree(parent); err != nil {
			return err
		}
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	d, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
