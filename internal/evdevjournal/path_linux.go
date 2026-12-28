package evdevjournal

import (
	"os"
	"path/filepath"
)

// DefaultPath resolves the one per-user journal without creating directories.
func DefaultPath() (string, error) {
	stateHome := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(stateHome) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		stateHome = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(stateHome, "keyz-elite-400", "evdev-recovery.json"), nil
}
