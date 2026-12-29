// Package privatefile stores small files which only the current user can access, in
// an already opened directory.
package privatefile

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
)

var (
	// ErrBusy reports a lock held by someone else.
	ErrBusy = errors.New("file is locked")
	// ErrUnsafe reports a link, a special file or one which others can access.
	ErrUnsafe = errors.New("a regular file private to the current user is required")
)

type LockMode int

const (
	Shared LockMode = iota
	Exclusive
)

// Lock creates the file if needed and never waits. Closing it releases the lock.
func Lock(root *os.Root, name string, mode LockMode) (*os.File, error) {
	f, _, err := open(root, name, os.O_RDWR|os.O_CREATE)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f, mode); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// Read refuses a file larger than limit.
func Read(root *os.Root, name string, limit int64) ([]byte, error) {
	f, info, err := open(root, name, os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info.Size() > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

func open(root *os.Root, name string, mode int) (*os.File, os.FileInfo, error) {
	// Opening a dangling link would otherwise report a missing file, or create one.
	if named, err := root.Lstat(name); err == nil && !Regular(named) {
		return nil, nil, fmt.Errorf("%s: %w", name, ErrUnsafe)
	}
	f, err := root.OpenFile(name, mode|OpenFlags, 0o600)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	// os.Root follows a link which stays in the directory, whatever the open flags.
	named, err := root.Lstat(name)
	if err != nil || !Regular(info) || !os.SameFile(info, named) {
		return nil, nil, errors.Join(fmt.Errorf("%s: %w", name, ErrUnsafe), err, f.Close())
	}
	return f, info, nil
}

// Replace publishes a complete file in place of target. After an error, the
// replacement may already be visible.
func Replace(root *os.Root, target string, raw []byte) error {
	name := "." + target + "-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	if err := root.Rename(name, target); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return SyncRoot(root)
}
