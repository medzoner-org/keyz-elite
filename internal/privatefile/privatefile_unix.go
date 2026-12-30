//go:build unix

package privatefile

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// OpenFlags refuses a link, and never waits on a special file.
const OpenFlags = unix.O_NOFOLLOW | unix.O_NONBLOCK

// tryLock never waits. On Linux and macOS EAGAIN and EWOULDBLOCK are the same value.
func tryLock(f *os.File, mode LockMode) error {
	how := unix.LOCK_SH
	if mode == Exclusive {
		how = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
	if errors.Is(err, unix.EAGAIN) {
		return ErrBusy
	}
	return err
}

// Regular reports whether info is a regular file only its owner can access.
func Regular(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0 && stat.Uid == uint32(os.Geteuid())
}

// SyncRoot confirms on disk the files created, renamed or removed in root.
func SyncRoot(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("persistence not confirmed: %w", err)
	}
	if err := dir.Sync(); err != nil {
		return errors.Join(fmt.Errorf("persistence not confirmed: %w", err), dir.Close())
	}
	return dir.Close()
}
