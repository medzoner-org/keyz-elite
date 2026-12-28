package evdevjournal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

const lockName = "evdev-recovery.lock"

var ErrBusy = errors.New("another evdev recovery operation holds the lock")

type Lease struct {
	mu   sync.Mutex
	root *os.Root
	file *os.File
	err  error
}

// Acquire takes the nonblocking per-directory lock. The private directory
// must already exist. Every participating process must use the same directory.
// The lock file must remain in place, including after releasing the lease.
func Acquire(dir string) (*Lease, error) {
	root, err := openRoot(dir)
	if err != nil {
		return nil, err
	}
	f, err := root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_NONBLOCK, filePerm)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open evdev recovery lock: %w", err), root.Close())
	}
	if err := lockFile(root, f); err != nil {
		return nil, errors.Join(err, f.Close(), root.Close())
	}
	return &Lease{root: root, file: f}, nil
}

func lockFile(root *os.Root, f *os.File) error {
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if !validLock(opened) {
		return ErrUnsafe
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return ErrBusy
		}
		return fmt.Errorf("lock evdev recovery: %w", err)
	}
	return checkLock(root, opened)
}

func checkLock(root *os.Root, opened os.FileInfo) error {
	current, err := root.Lstat(lockName)
	if err != nil {
		return err
	}
	if !validLock(current) || !os.SameFile(opened, current) {
		return ErrUnsafe
	}
	return nil
}

func validLock(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm() == filePerm &&
		stat.Uid == uint32(os.Geteuid()) && stat.Nlink == 1
}

func (l *Lease) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		l.err = errors.Join(l.root.Close(), l.file.Close())
		l.file, l.root = nil, nil
	}
	return l.err
}

// Load reads from the directory pinned by the live lease.
func (l *Lease) Load(name string) (Entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.check(name); err != nil {
		return Entry{}, err
	}
	return loadAt(l.root, name)
}

func (l *Lease) check(name string) error {
	if l.root == nil || !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." || name == lockName || strings.HasPrefix(name, tempPrefix) {
		return ErrUnsafe
	}
	lock, err := l.file.Stat()
	if err != nil {
		return err
	}
	return checkLock(l.root, lock)
}

// Finalize removes a verified journal under the live lease. The caller must
// verify the exact instance and original values without writing to evdev.
// verify must not call methods on this lease. A sync error means the removal
// may already be visible, but its persistence was not confirmed.
func (l *Lease) Finalize(name string, verify func(Entry) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if verify == nil {
		return ErrUnsafe
	}
	if err := l.check(name); err != nil {
		return err
	}
	f, opened, err := openJournal(l.root, name)
	if err != nil {
		return err
	}
	defer f.Close() // Pin the verified inode until after the unlink.
	entry, err := readJournal(f)
	if err != nil {
		return err
	}
	if err := verify(entry); err != nil {
		return err
	}
	current, err := loadAt(l.root, name)
	if err != nil {
		return err
	}
	if current != entry {
		return ErrUnsafe
	}
	if err := l.check(name); err != nil {
		return err
	}
	info, err := l.root.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(opened, info) {
		return ErrUnsafe
	}
	if err := l.root.Remove(name); err != nil {
		return err
	}
	return syncRoot(l.root)
}
