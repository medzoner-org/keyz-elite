//go:build unix

package engine

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// openBackup does not follow a link, nor block on a special file.
func openBackup(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
}

func private(info os.FileInfo) bool { return info.Mode().Perm()&0o077 == 0 }

func publishBackup(dir *os.File, temporary, path string) error {
	if err := os.Link(temporary, path); err != nil {
		return fmt.Errorf("publishing the backup: %w", err)
	}
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("backup persistence not confirmed: %w", err)
	}
	return nil
}
