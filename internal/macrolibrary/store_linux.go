package macrolibrary

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

const snapshotName = "collection.json"

var (
	ErrStale       = errors.New("macro collection changed; reload before saving")
	ErrBusy        = errors.New("macro collection is busy")
	ErrUnsafeStore = errors.New("macro collection requires a private store owned by the current user")
)

// Revision identifies the bytes that were read. Its zero value means that
// there is no snapshot yet.
type Revision [sha256.Size]byte

type Snapshot struct {
	Revision Revision
	Macros   []Macro
}

// Store owns one snapshot in a dedicated, already existing private directory.
// dir must come from trusted application state, not from an imported document.
type Store struct {
	dir    string
	parent *os.Root
}

func NewStore(dir string) Store { return Store{dir: dir} }

// NewStoreAt resolves one child directory relative to a trusted, open root.
// The caller retains ownership of parent and must keep it open during use.
func NewStoreAt(parent *os.Root, child string) Store { return Store{dir: child, parent: parent} }

func (s Store) Load() (Snapshot, error) {
	root, lock, err := s.open(unix.LOCK_SH)
	if err != nil {
		return Snapshot{}, err
	}
	defer root.Close()
	defer lock.Close()
	return loadSnapshot(root)
}

// Save validates all macros, refuses stale revisions, and replaces the
// snapshot atomically. A directory sync failure requires reloading the store
// because the replacement may already be visible.
func (s Store) Save(base Revision, macros []Macro) (Revision, error) {
	var raw bytes.Buffer
	if err := EncodeCollection(&raw, macros); err != nil {
		return Revision{}, err
	}
	root, lock, err := s.open(unix.LOCK_EX)
	if err != nil {
		return Revision{}, err
	}
	defer root.Close()
	defer lock.Close()
	current, err := loadSnapshot(root)
	if err != nil {
		return Revision{}, err
	}
	if current.Revision != base {
		return Revision{}, ErrStale
	}
	next := sha256.Sum256(raw.Bytes())
	if err := replaceSnapshot(root, lock, raw.Bytes()); err != nil {
		return Revision{}, fmt.Errorf("save macro snapshot: %w", err)
	}
	return next, nil
}

func (s Store) open(mode int) (*os.Root, *os.File, error) {
	root, info, err := s.openRoot()
	if err != nil {
		return nil, nil, err
	}
	lock, err := root.Open(".")
	if err != nil {
		return nil, nil, errors.Join(err, root.Close())
	}
	if err := lockDirectory(lock, info, mode); err != nil {
		return nil, nil, errors.Join(err, lock.Close(), root.Close())
	}
	return root, lock, nil
}

func (s Store) openRoot() (*os.Root, os.FileInfo, error) {
	stat, open := os.Lstat, os.OpenRoot
	if s.parent != nil {
		if !filepath.IsLocal(s.dir) || s.dir == "." || filepath.Base(s.dir) != s.dir {
			return nil, nil, ErrUnsafeStore
		}
		stat, open = s.parent.Lstat, s.parent.OpenRoot
	}
	if s.parent == nil && (!filepath.IsAbs(s.dir) || filepath.Clean(s.dir) != s.dir) {
		return nil, nil, ErrUnsafeStore
	}
	info, err := stat(s.dir)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() || !privateMode(info, 0o700) {
		return nil, nil, ErrUnsafeStore
	}
	root, err := open(s.dir)
	return root, info, err
}

func lockDirectory(dir *os.File, info os.FileInfo, mode int) error {
	opened, err := dir.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) || !privateMode(opened, 0o700) {
		return ErrUnsafeStore
	}
	err = unix.Flock(int(dir.Fd()), mode|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrBusy
	}
	if err != nil {
		return fmt.Errorf("lock macro snapshot: %w", err)
	}
	return nil
}

func loadSnapshot(root *os.Root) (Snapshot, error) {
	entry, err := root.Lstat(snapshotName)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{Macros: []Macro{}}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	if !privateSnapshot(entry) {
		return Snapshot{}, ErrUnsafeStore
	}
	f, err := root.OpenFile(snapshotName, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return Snapshot{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Snapshot{}, err
	}
	if !os.SameFile(entry, info) || !privateSnapshot(info) {
		return Snapshot{}, ErrUnsafeStore
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxCollection+1))
	if err != nil {
		return Snapshot{}, err
	}
	macros, err := DecodeCollection(bytes.NewReader(raw))
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Revision: sha256.Sum256(raw), Macros: macros}, nil
}

func privateSnapshot(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && privateMode(info, 0o600) && stat.Nlink == 1
}

func privateMode(info os.FileInfo, mode os.FileMode) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().Perm() == mode && stat.Uid == uint32(os.Geteuid())
}

func replaceSnapshot(root *os.Root, dir *os.File, raw []byte) error {
	name := fmt.Sprintf(".snapshot-%s", rand.Text())
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = writeSnapshot(f, raw)
	if err := errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	if err := root.Rename(name, snapshotName); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return dir.Sync()
}

func writeSnapshot(f *os.File, raw []byte) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !privateMode(info, 0o600) {
		return ErrUnsafeStore
	}
	if _, err := f.Write(raw); err != nil {
		return err
	}
	return f.Sync()
}
