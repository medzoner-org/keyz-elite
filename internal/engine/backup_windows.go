package engine

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"

	"keyz-elite-400/internal/statedir"
)

// openBackup opens a link itself, which is then refused as not regular.
func openBackup(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
}

// private is always true: Windows has no permission bits, the file inherits the
// access rights of its directory.
func private(os.FileInfo) bool { return true }

// publishBackup moves the file: Windows cannot flush the directory of a link.
func publishBackup(_ *os.File, temporary, path string) error {
	if err := statedir.RenameNew(temporary, path); err != nil {
		return fmt.Errorf("publishing the backup: %w", err)
	}
	return nil
}
