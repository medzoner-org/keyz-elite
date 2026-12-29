package localprofile

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// openFlags refuses a link, and never waits on a special file.
const openFlags = unix.O_NOFOLLOW | unix.O_NONBLOCK

// tryLock never waits. On Linux EAGAIN and EWOULDBLOCK are the same value.
func tryLock(f *os.File, mode lockMode) error {
	how := unix.LOCK_SH
	if mode == exclusive {
		how = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
	if errors.Is(err, unix.EAGAIN) {
		return ErrBusy
	}
	return err
}

func privateRegularFile(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0 && stat.Uid == uint32(os.Geteuid())
}

// publish hard-links the document to its final name. Link refuses to replace an
// existing path, which is what keeps a published revision immutable.
func publish(root *os.Root, temp, name string) error {
	if err := root.Link(temp, name); err != nil {
		return err
	}
	// A leftover temporary file after a failed removal is harmless: it is
	// never read and the next Append removes it before publishing.
	_ = root.Remove(temp)
	return syncRoot(root)
}

// syncRoot confirms the publication on disk, as SaveBackup does for a
// recovery snapshot.
func syncRoot(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("local profile history: persistence not confirmed: %w", err)
	}
	if err := dir.Sync(); err != nil {
		return errors.Join(fmt.Errorf("local profile history: persistence not confirmed: %w", err), dir.Close())
	}
	return dir.Close()
}
