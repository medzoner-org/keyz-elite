package statedir

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Path returns the directory without creating it.
func Path() (string, error) {
	local, err := os.UserCacheDir() // %LocalAppData%, which is not only a cache.
	if err != nil {
		return "", err
	}
	return filepath.Join(local, "keyz-elite-400"), nil
}

// Private reports whether info is a directory and not a link. Windows has no
// permission bits: only the user can access what is below %LocalAppData%.
func Private(info os.FileInfo) bool { return info.IsDir() }

// EnsureTree creates the directory. Windows cannot flush its entry.
func EnsureTree(dir string) error { return os.MkdirAll(dir, 0o700) }

// RenameNew never replaces an existing file, and returns once the new name is on
// the disk.
func RenameNew(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, target, windows.MOVEFILE_WRITE_THROUGH)
}

// Resolve returns the real path of an existing directory. Unlike EvalSymlinks, it
// also resolves a drive letter which only stands for another directory (subst).
func Resolve(dir string) (string, error) {
	d, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer d.Close()
	path := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(d.Fd()), &path[0], uint32(len(path)), 0)
	if err != nil {
		return "", err
	}
	if int(n) >= len(path) {
		return "", windows.ERROR_BUFFER_OVERFLOW
	}
	return windows.UTF16ToString(path[:n]), nil
}
