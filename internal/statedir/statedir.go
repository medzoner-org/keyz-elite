// Package statedir locates the private application state directory.
package statedir

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
