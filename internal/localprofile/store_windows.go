package localprofile

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"keyz-elite-400/internal/statedir"
)

// openFlags opens a link itself, which is then refused as not regular.
const openFlags = windows.FILE_FLAG_OPEN_REPARSE_POINT

// tryLock never waits. Windows releases the lock when the file is closed.
func tryLock(f *os.File, mode lockMode) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if mode == exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return ErrBusy
	}
	return err
}

// privateRegularFile has no permission bits to check: only the user can access
// what is below %LocalAppData%.
func privateRegularFile(info os.FileInfo) bool { return info.Mode().IsRegular() }

// publish never replaces an existing file, and returns once the new name is on
// the disk.
func publish(root *os.Root, temp, name string) error {
	return statedir.RenameNew(filepath.Join(root.Name(), temp), filepath.Join(root.Name(), name))
}

// syncRoot has nothing to do: Windows cannot flush a directory. NTFS journals its
// changes in order, so a crash can only lose the latest ones.
func syncRoot(*os.Root) error { return nil }
