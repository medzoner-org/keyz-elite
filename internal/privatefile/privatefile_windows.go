package privatefile

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// OpenFlags opens a link itself, which is then refused as not regular.
const OpenFlags = windows.FILE_FLAG_OPEN_REPARSE_POINT

// tryLock never waits. Windows releases the lock when the file is closed.
func tryLock(f *os.File, mode LockMode) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if mode == Exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return ErrBusy
	}
	return err
}

// Regular has no permission bits to check: only the user can access what is below
// %LocalAppData%.
func Regular(info os.FileInfo) bool { return info.Mode().IsRegular() }

// SyncRoot has nothing to do: Windows cannot flush a directory. NTFS journals its
// changes in order, so a crash can only lose the latest ones.
func SyncRoot(*os.Root) error { return nil }
