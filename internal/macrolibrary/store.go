package macrolibrary

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"keyz-elite-400/internal/privatefile"
	"keyz-elite-400/internal/statedir"
)

const (
	snapshotName = "collection.json"
	lockName     = "lock"
)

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
	root, lock, err := s.open(privatefile.Shared)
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
	root, lock, err := s.open(privatefile.Exclusive)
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
	if err := privatefile.Replace(root, snapshotName, raw.Bytes()); err != nil {
		return Revision{}, fmt.Errorf("save macro snapshot: %w", err)
	}
	return next, nil
}

func (s Store) open(mode privatefile.LockMode) (*os.Root, *os.File, error) {
	root, err := s.openRoot()
	if err != nil {
		return nil, nil, err
	}
	lock, err := privatefile.Lock(root, lockName, mode)
	if err != nil {
		return nil, nil, errors.Join(storeError(err), root.Close())
	}
	return root, lock, nil
}

// storeError names the errors which callers tell apart.
func storeError(err error) error {
	if errors.Is(err, privatefile.ErrBusy) {
		return ErrBusy
	}
	if errors.Is(err, privatefile.ErrUnsafe) {
		return ErrUnsafeStore
	}
	return err
}

func (s Store) openRoot() (*os.Root, error) {
	stat, open := os.Lstat, os.OpenRoot
	if s.parent != nil {
		if !filepath.IsLocal(s.dir) || s.dir == "." || filepath.Base(s.dir) != s.dir {
			return nil, ErrUnsafeStore
		}
		stat, open = s.parent.Lstat, s.parent.OpenRoot
	}
	if s.parent == nil && (!filepath.IsAbs(s.dir) || filepath.Clean(s.dir) != s.dir) {
		return nil, ErrUnsafeStore
	}
	info, err := stat(s.dir)
	if err != nil {
		return nil, err
	}
	if !statedir.Private(info) {
		return nil, ErrUnsafeStore
	}
	root, err := open(s.dir)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	if !os.SameFile(info, opened) || !statedir.Private(opened) {
		return nil, errors.Join(ErrUnsafeStore, root.Close())
	}
	return root, nil
}

func loadSnapshot(root *os.Root) (Snapshot, error) {
	raw, err := privatefile.Read(root, snapshotName, maxCollection)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{Macros: []Macro{}}, nil
	}
	if err != nil {
		return Snapshot{}, storeError(err)
	}
	macros, err := DecodeCollection(bytes.NewReader(raw))
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Revision: sha256.Sum256(raw), Macros: macros}, nil
}
