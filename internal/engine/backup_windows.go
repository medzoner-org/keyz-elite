package engine

import (
	"errors"

	"keyz-elite-400/internal/keyz"
)

// loadBackup stops every restorable change before the keyboard is read: private
// backup files are not implemented on Windows.
func loadBackup(string) (keyz.Profile, error) {
	return keyz.Profile{}, errors.New("backups are not supported on Windows yet")
}
