package engine

import (
	"os"

	"golang.org/x/sys/windows"
)

// openBackup opens a link itself, which is then refused as not regular.
func openBackup(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

// private is always true: Windows has no permission bits, the file inherits the
// access rights of its directory.
func private(os.FileInfo) bool { return true }

// syncDirectory does nothing: Windows cannot flush a directory. The file itself
// was flushed before its publication.
func syncDirectory(*os.File) error { return nil }
