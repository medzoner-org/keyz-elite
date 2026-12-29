package localprofile

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/privatefile"
)

const (
	MaxProfiles     = 32
	pendingName     = ".pending"
	profileIDLength = 26
)

var (
	ErrUnknownProfile = errors.New("unknown local profile")
	ErrProfileLimit   = errors.New("local profile library is full")
	ErrStaleProfile   = errors.New("local profile changed; refresh the list and try again")
)

// ProfileID is a generated, opaque identifier independent of the display name.
type ProfileID string

func ParseProfileID(value string) (ProfileID, error) {
	if len(value) != profileIDLength || strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7')
	}) != -1 {
		return "", ErrUnknownProfile
	}
	return ProfileID(value), nil
}

type Entry struct {
	ID ProfileID
	Revision
}

// Library owns one v1 History per saved profile in a dedicated private
// directory. Its non-blocking lock serializes changes across desktop processes.
type Library struct{ dir string }

func NewLibrary(dir string) *Library { return &Library{dir: dir} }

func (l *Library) List() ([]Entry, error) {
	return withLibrary(l, privatefile.Shared, func(root *os.Root) ([]Entry, error) {
		ids, err := scanLibrary(root)
		if err != nil {
			return nil, err
		}
		entries := make([]Entry, 0, len(ids))
		for _, id := range ids {
			current, err := readCurrent(root, id)
			if err != nil {
				return nil, err
			}
			entries = append(entries, Entry{id, current})
		}
		return entries, nil
	})
}

func (l *Library) Create(profile Profile) (Entry, error) {
	raw, err := profile.Export()
	if err != nil {
		return Entry{}, err
	}
	return withLibrary(l, privatefile.Exclusive, func(root *os.Root) (Entry, error) {
		return addProfile(root, profile, raw)
	})
}

func (l *Library) Duplicate(id ProfileID, base RevisionID, name Name) (Entry, error) {
	return withLibrary(l, privatefile.Exclusive, func(root *os.Root) (Entry, error) {
		current, err := readCurrent(root, id)
		if err != nil {
			return Entry{}, err
		}
		if current.ID != base {
			return Entry{}, ErrStaleProfile
		}
		profile := current.Profile
		profile.Name = name
		raw, err := profile.Export()
		if err != nil {
			return Entry{}, err
		}
		return addProfile(root, profile, raw)
	})
}

func (l *Library) Rename(id ProfileID, base RevisionID, name Name) (Entry, error) {
	return l.change(id, base, func(_ *os.Root, profile Profile) (Profile, error) {
		profile.Name = name
		return profile, nil
	})
}

func (l *Library) Save(id ProfileID, base RevisionID, effect Effect, level keyz.Brightness) (Entry, error) {
	return l.change(id, base, func(_ *os.Root, profile Profile) (Profile, error) {
		profile.Effect, profile.Level = effect, level
		return profile, nil
	})
}

// Restore republishes the old snapshot as the current revision, without
// truncating history or changing the simulation or a physical keyboard.
func (l *Library) Restore(id ProfileID, base, target RevisionID) (Entry, error) {
	return l.change(id, base, func(root *os.Root, _ Profile) (Profile, error) {
		if target == 0 || target > maxRevisionID {
			return Profile{}, ErrUnknownRevision
		}
		return loadRevision(root, target)
	})
}

func (l *Library) History(id ProfileID) ([]Revision, error) {
	return withLibrary(l, privatefile.Shared, func(root *os.Root) ([]Revision, error) {
		history, err := openProfile(root, id)
		if err != nil {
			return nil, err
		}
		defer history.Close()
		return listRevisions(history)
	})
}

func (l *Library) Current(id ProfileID, base RevisionID) (Profile, error) {
	return withLibrary(l, privatefile.Shared, func(root *os.Root) (Profile, error) {
		current, err := readCurrent(root, id)
		if err != nil {
			return Profile{}, err
		}
		if current.ID != base {
			return Profile{}, ErrStaleProfile
		}
		return current.Profile, nil
	})
}

func (l *Library) Delete(id ProfileID, base RevisionID) error {
	_, err := withLibrary(l, privatefile.Exclusive, func(root *os.Root) (struct{}, error) {
		var done struct{}
		current, err := readCurrent(root, id)
		if err != nil {
			return done, err
		}
		if current.ID != base {
			return done, ErrStaleProfile
		}
		if err := clearPending(root); err != nil {
			return done, err
		}
		if err := root.Rename(string(id), pendingName); err != nil {
			return done, err
		}
		// Commit removal from the catalogue before discarding the history.
		if err := privatefile.SyncRoot(root); err != nil {
			return done, err
		}
		return done, clearPending(root)
	})
	return err
}

func (l *Library) change(id ProfileID, base RevisionID, edit func(*os.Root, Profile) (Profile, error)) (Entry, error) {
	return withLibrary(l, privatefile.Exclusive, func(root *os.Root) (Entry, error) {
		history, err := openProfile(root, id)
		if err != nil {
			return Entry{}, err
		}
		defer history.Close()
		current, err := latestRevision(history)
		if err != nil {
			return Entry{}, err
		}
		if current.ID != base {
			return Entry{}, ErrStaleProfile
		}
		profile, err := edit(history, current.Profile)
		if err != nil {
			return Entry{}, err
		}
		if profile == current.Profile {
			return Entry{id, current}, nil
		}
		raw, err := profile.Export()
		if err != nil {
			return Entry{}, err
		}
		revision, err := appendRevision(history, raw)
		return Entry{id, Revision{revision, profile}}, err
	})
}

func withLibrary[T any](l *Library, mode privatefile.LockMode, run func(*os.Root) (T, error)) (T, error) {
	var zero T
	root, err := openStore(l.dir)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	lock, err := lockStore(root, mode)
	if err != nil {
		return zero, err
	}
	defer lock.Close()
	return run(root)
}

func addProfile(root *os.Root, profile Profile, raw []byte) (Entry, error) {
	ids, err := scanLibrary(root)
	if err != nil {
		return Entry{}, err
	}
	if len(ids) == MaxProfiles {
		return Entry{}, ErrProfileLimit
	}
	if err := clearPending(root); err != nil {
		return Entry{}, err
	}
	var entropy [16]byte
	// Since Go 1.24, Read fills the buffer or terminates the process.
	rand.Read(entropy[:])
	id := ProfileID(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(entropy[:]))
	if slices.Contains(ids, id) {
		return Entry{}, errors.New("local profile identifier collision; try again")
	}
	if err := root.Mkdir(pendingName, 0o700); err != nil {
		return Entry{}, err
	}
	history, err := openChildStore(root, pendingName)
	if err != nil {
		return Entry{}, err
	}
	defer history.Close()
	revision, err := appendRevision(history, raw)
	if err != nil {
		return Entry{}, err
	}
	if err := root.Rename(pendingName, string(id)); err != nil {
		return Entry{}, err
	}
	return Entry{id, Revision{revision, profile}}, privatefile.SyncRoot(root)
}

func scanLibrary(root *os.Root) ([]ProfileID, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(MaxProfiles + 3) // profiles, lock, staging, overflow
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	ids := make([]ProfileID, 0, min(len(entries), MaxProfiles))
	for _, entry := range entries {
		switch entry.Name() {
		case lockName:
			continue // the open lock descriptor was already checked
		case pendingName:
			if !entry.IsDir() {
				return nil, ErrStoreIntegrity
			}
		default:
			id, err := ParseProfileID(entry.Name())
			if err != nil || !entry.IsDir() || len(ids) == MaxProfiles {
				return nil, ErrStoreIntegrity
			}
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func openProfile(root *os.Root, id ProfileID) (*os.Root, error) {
	if _, err := ParseProfileID(string(id)); err != nil {
		return nil, err
	}
	history, err := openChildStore(root, string(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrUnknownProfile
	}
	return history, err
}

func openChildStore(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrUnsafeStore
	}
	child, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if err := checkStoreRoot(child); err != nil {
		return nil, errors.Join(err, child.Close())
	}
	return child, nil
}

func readCurrent(root *os.Root, id ProfileID) (Revision, error) {
	history, err := openProfile(root, id)
	if err != nil {
		return Revision{}, err
	}
	defer history.Close()
	return latestRevision(history)
}

func latestRevision(root *os.Root) (Revision, error) {
	lock, err := lockStore(root, privatefile.Shared)
	if err != nil {
		return Revision{}, err
	}
	defer lock.Close()
	state, err := scanStore(root)
	if err != nil {
		return Revision{}, err
	}
	if len(state.revisions) == 0 {
		return Revision{}, fmt.Errorf("%w: missing initial revision", ErrStoreIntegrity)
	}
	id := state.revisions[len(state.revisions)-1]
	profile, err := loadRevision(root, id)
	return Revision{id, profile}, err
}

// clearPending discards only known entries, never recursively removes a
// directory. A crash during cleanup leaves a staging directory to retry.
func clearPending(root *os.Root) error {
	staged, err := openChildStore(root, pendingName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer staged.Close()
	lock, err := lockStore(staged, privatefile.Exclusive)
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := scanStore(staged)
	if err != nil {
		return err
	}
	for _, id := range state.revisions {
		if err := staged.Remove(id.fileName()); err != nil {
			return err
		}
	}
	if err := resetTemps(staged, state.temps); err != nil {
		return err
	}
	// Windows only removes what is closed. The library lock still protects both.
	if err := errors.Join(lock.Close(), staged.Remove(lockName), staged.Close()); err != nil {
		return err
	}
	if err := root.Remove(pendingName); err != nil {
		return err
	}
	return privatefile.SyncRoot(root)
}
