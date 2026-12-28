package engine

import (
	"os"

	"golang.org/x/sys/windows"
)

// openBackup opens a link itself, which is then refused as not regular.
func openBackup(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
}

// private is always true: Windows has no permission bits, the file inherits the
// access rights of its directory.
func private(os.FileInfo) bool { return true }

// syncDirectory does nothing: Windows cannot flush a directory. The file itself
// was flushed before its publication.
func syncDirectory(*os.File) error { return nil }
