package localprofile

// This file adds a bounded, append-only local history on top of the profile
// codec. A store is one caller-provided directory holding one immutable file
// per revision: Append publishes a new file, never replaces an existing
// path, and prunes the oldest revision beyond MaxRevisions. Identifiers are
// typed RevisionID values parsed only from the fixed store file names, so a
// profile name or any other display value never reaches the filesystem.
// os.Root confines every operation to the store directory and every read is
// bounded. Restoring a revision means re-importing its document through
// Import: this file never touches a device, a transport or a command line.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	// MaxRevisions bounds the visible history. The on-disk store may
	// temporarily contain one extra revision until retention completes.
	MaxRevisions = 64

	// maxStoreEntries bounds every directory scan: revisions, the lock file
	// and leftover temporary files. A larger directory is refused instead of
	// being scanned without bound.
	maxStoreEntries = MaxRevisions + 8

	revisionPrefix = "rev-"
	revisionSuffix = ".json"
	revisionDigits = 10

	// maxRevisionID is the largest identifier whose fixed-width file name
	// stays valid; Append refuses to hand out more.
	maxRevisionID = 9999999999

	lockName   = "history.lock"
	tempPrefix = ".tmp-"

	scanBatch = 32
)

// RevisionID identifies one stored revision. It is parsed only from the
// fixed-width store file names, never from a profile name or any other
// display value.
type RevisionID uint64

// String returns the fixed-width decimal form used in store file names.
func (id RevisionID) String() string {
	return fmt.Sprintf("%010d", uint64(id))
}

// ParseRevisionID accepts the canonical public identifier.
func ParseRevisionID(digits string) (RevisionID, error) {
	if len(digits) != revisionDigits {
		return 0, ErrUnknownRevision
	}
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return 0, ErrUnknownRevision
		}
	}
	id, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrUnknownRevision
	}
	return RevisionID(id), nil
}

// fileName is the only path built from an identifier.
func (id RevisionID) fileName() string {
	return fmt.Sprintf("%s%s%s", revisionPrefix, id.String(), revisionSuffix)
}

// Revision is one history entry: its identifier and the profile re-imported
// from the stored document.
type Revision struct {
	ID      RevisionID
	Profile Profile
}

var (
	// ErrBusy reports an incompatible operation rather than waiting on it.
	ErrBusy = errors.New("concurrent operation on the local profile history refused")
	// ErrUnknownRevision reports an identifier with no stored file.
	ErrUnknownRevision = errors.New("unknown local profile revision")
	// ErrUnsafeStore reports a store directory that is not a private
	// directory owned by the current user, or is reached through a symbolic
	// link.
	ErrUnsafeStore = errors.New("a private local profile history directory owned by the user is required")
	// ErrStoreIntegrity reports content outside the store layout: an
	// unexpected entry, a non-regular or non-private file, a size outside
	// the codec bound or a document the codec refuses.
	ErrStoreIntegrity = errors.New("local profile revision store corrupted")
)

// History reads and appends local profile revisions inside one directory.
// It holds no open handle: every operation re-opens the store and re-checks
// its invariants, so a History value is safe for concurrent use.
type History struct {
	dir string
}

// NewHistory returns a history rooted at dir. The directory must already
// exist, must not be a symbolic link, and must be private to the current
// user; every operation re-checks those conditions.
func NewHistory(dir string) (*History, error) {
	if dir == "" {
		return nil, errors.New("empty local profile history directory")
	}
	root, err := openStore(dir)
	if err != nil {
		return nil, err
	}
	if err := root.Close(); err != nil {
		return nil, fmt.Errorf("local profile history: %w", err)
	}
	return &History{dir: dir}, nil
}

// Append publishes profile as the newest revision and returns its
// identifier. The stored bytes are exactly profile.Export(): one immutable
// file per revision, published atomically without replacing any existing
// path. The oldest is pruned only once the successor is durable. A
// concurrent operation is refused with ErrBusy.
func (h *History) Append(profile Profile) (RevisionID, error) {
	raw, err := profile.Export()
	if err != nil {
		return 0, err
	}
	root, err := openStore(h.dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	return appendRevision(root, raw)
}

func appendRevision(root *os.Root, raw []byte) (RevisionID, error) {
	// Closing the lock file releases the flock.
	lock, err := lockStore(root, unix.LOCK_EX)
	if err != nil {
		return 0, err
	}
	defer lock.Close()

	state, err := scanStore(root)
	if err != nil {
		return 0, err
	}
	for _, id := range state.revisions {
		if _, err := loadRevision(root, id); err != nil {
			return 0, err
		}
	}
	if err := resetTemps(root, state.temps); err != nil {
		return 0, err
	}
	next := RevisionID(1)
	if len(state.revisions) > 0 {
		next = state.revisions[len(state.revisions)-1] + 1
	}
	if next > maxRevisionID {
		return 0, fmt.Errorf("local profile history: identifier exhausted after revision %s", state.revisions[len(state.revisions)-1])
	}
	if len(state.revisions) > MaxRevisions {
		// A previous run stopped between publication and pruning. Confirm
		// the visible successor is durable before repairing retention.
		if err := syncRoot(root); err != nil {
			return 0, err
		}
		if err := pruneRevision(root, state.revisions[0]); err != nil {
			return 0, err
		}
		state.revisions = state.revisions[1:]
	}
	return commitRevision(root, state.revisions, next, raw)
}

func commitRevision(root *os.Root, prior []RevisionID, id RevisionID, raw []byte) (RevisionID, error) {
	if err := publishRevision(root, id, raw); err != nil {
		return 0, err
	}
	if len(prior) == MaxRevisions {
		if err := pruneRevision(root, prior[0]); err != nil {
			return id, fmt.Errorf("revision %s published; retention not confirmed: %w", id, err)
		}
	}
	return id, nil
}

func pruneRevision(root *os.Root, id RevisionID) error {
	if err := root.Remove(id.fileName()); err != nil {
		return fmt.Errorf("local profile history: pruning revision %s: %w", id, err)
	}
	return syncRoot(root)
}

// Load re-imports one revision through the localprofile codec. It reads at
// most MaxBytes and follows no symbolic link. Restoring a revision is
// exactly this re-import; no hardware or transport is involved.
func (h *History) Load(id RevisionID) (Profile, error) {
	if id == 0 || id > maxRevisionID {
		return Profile{}, fmt.Errorf("%w: identifier %d", ErrUnknownRevision, id)
	}
	root, err := openStore(h.dir)
	if err != nil {
		return Profile{}, err
	}
	defer root.Close()
	return loadRevision(root, id)
}

// List returns the latest MaxRevisions, newest first. It verifies at most
// MaxRevisions+1 documents and refuses while an Append holds the lock.
func (h *History) List() ([]Revision, error) {
	root, err := openStore(h.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return listRevisions(root)
}

func listRevisions(root *os.Root) ([]Revision, error) {
	lock, err := lockStore(root, unix.LOCK_SH)
	if err != nil {
		return nil, err
	}
	defer lock.Close()

	state, err := scanStore(root)
	if err != nil {
		return nil, err
	}
	revisions := make([]Revision, 0, min(len(state.revisions), MaxRevisions))
	for i := len(state.revisions) - 1; i >= 0; i-- {
		id := state.revisions[i]
		profile, err := loadRevision(root, id)
		if err != nil {
			return nil, err
		}
		if len(revisions) < MaxRevisions {
			revisions = append(revisions, Revision{ID: id, Profile: profile})
		}
	}
	return revisions, nil
}

// openStore resolves dir and re-checks its invariants on every operation:
// no symbolic link on the store path itself, then a private directory owned
// by the current user, confined by os.Root.
func openStore(dir string) (*os.Root, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("local profile history: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrUnsafeStore
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("local profile history: %w", err)
	}
	if err := checkStoreRoot(root); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func checkStoreRoot(root *os.Root) error {
	info, err := root.Lstat(".")
	if err != nil {
		return fmt.Errorf("local profile history: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm()&0o077 != 0 || stat.Uid != uint32(os.Geteuid()) {
		return ErrUnsafeStore
	}
	return nil
}

// lockStore takes the store lock without waiting. On Linux EAGAIN and
// EWOULDBLOCK are the same value, so a meeting operation reports ErrBusy
// instead of blocking.
func lockStore(root *os.Root, how int) (*os.File, error) {
	lock, err := root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, fmt.Errorf("local profile history: lock: %w", err)
	}
	info, err := lock.Stat()
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	if !privateRegularFile(info) {
		return nil, errors.Join(fmt.Errorf("%w: lock is not regular or not private", ErrStoreIntegrity), lock.Close())
	}
	err = unix.Flock(int(lock.Fd()), how|unix.LOCK_NB)
	if err == nil {
		return lock, nil
	}
	if errors.Is(err, unix.EAGAIN) {
		return nil, errors.Join(ErrBusy, lock.Close())
	}
	return nil, errors.Join(fmt.Errorf("local profile history: lock: %w", err), lock.Close())
}

// storeState is one bounded scan of the store directory.
type storeState struct {
	revisions []RevisionID // ascending
	temps     []string
}

// scanStore reads the directory once, bounded by maxStoreEntries, and
// refuses any entry outside the store layout instead of guessing.
func scanStore(root *os.Root) (storeState, error) {
	var state storeState
	dir, err := root.Open(".")
	if err != nil {
		return state, fmt.Errorf("local profile history: opening the directory: %w", err)
	}
	defer dir.Close()
	total := 0
	for {
		entries, err := dir.ReadDir(scanBatch)
		if err != nil && !errors.Is(err, io.EOF) {
			return state, fmt.Errorf("local profile history: reading the directory: %w", err)
		}
		for _, entry := range entries {
			total++
			if total > maxStoreEntries {
				return state, fmt.Errorf("%w: more than %d entries in the history directory", ErrStoreIntegrity, maxStoreEntries)
			}
			if err := classifyEntry(&state, entry); err != nil {
				return state, err
			}
		}
		if len(entries) < scanBatch {
			break
		}
	}
	slices.Sort(state.revisions)
	if len(state.revisions) > MaxRevisions+1 {
		return state, fmt.Errorf("%w: too many revisions", ErrStoreIntegrity)
	}
	return state, nil
}

func classifyEntry(state *storeState, entry os.DirEntry) error {
	name := entry.Name()
	if name == lockName {
		return nil
	}
	if suffix, matched := strings.CutPrefix(name, tempPrefix); matched {
		_, parseErr := ParseRevisionID(suffix)
		info, statErr := entry.Info()
		if parseErr != nil || statErr != nil || !privateRegularFile(info) {
			return fmt.Errorf("%w: invalid temporary entry %q", ErrStoreIntegrity, name)
		}
		state.temps = append(state.temps, name)
		return nil
	}
	id, ok := parseRevisionName(name)
	if !ok {
		return fmt.Errorf("%w: unexpected entry %q in the history directory", ErrStoreIntegrity, name)
	}
	if entry.Type()&os.ModeType != 0 {
		return fmt.Errorf("%w: revision %s is not a regular file", ErrStoreIntegrity, id)
	}
	state.revisions = append(state.revisions, id)
	return nil
}

// parseRevisionName accepts only the fixed store shape rev-<10 digits>.json
// with a non-zero identifier; display values never reach this parser.
func parseRevisionName(name string) (RevisionID, bool) {
	width := len(revisionPrefix) + revisionDigits + len(revisionSuffix)
	if len(name) != width || !strings.HasPrefix(name, revisionPrefix) || !strings.HasSuffix(name, revisionSuffix) {
		return 0, false
	}
	id, err := ParseRevisionID(name[len(revisionPrefix) : len(name)-len(revisionSuffix)])
	return id, err == nil
}

// resetTemps removes leftover temporary files from an interrupted Append.
// They are never read, so removal failures are reported but never guessed
// away.
func resetTemps(root *os.Root, temps []string) error {
	for _, temp := range temps {
		if err := root.Remove(temp); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("local profile history: temporary file %q: %w", temp, err)
		}
	}
	return nil
}

// publishRevision writes the document to a private temporary file, syncs it,
// then hard-links it to the final name. Link refuses to replace an existing
// path, which is what keeps a published revision immutable.
func publishRevision(root *os.Root, id RevisionID, raw []byte) error {
	temp := fmt.Sprintf("%s%s", tempPrefix, id.String())
	return publishDocument(root, temp, id.fileName(), raw)
}

func publishDocument(root *os.Root, temp, name string, raw []byte) error {
	f, err := root.OpenFile(temp, os.O_RDWR|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return fmt.Errorf("local profile: temporary file: %w", err)
	}
	if err := writeAndSync(f, raw); err != nil {
		return errors.Join(err, f.Close(), root.Remove(temp))
	}
	if err := f.Close(); err != nil {
		return errors.Join(fmt.Errorf("local profile history: close: %w", err), root.Remove(temp))
	}
	if err := root.Link(temp, name); err != nil {
		return errors.Join(fmt.Errorf("local profile: publishing document: %w", err), root.Remove(temp))
	}
	// A leftover temporary file after a failed removal is harmless: it is
	// never read and the next Append removes it before publishing.
	_ = root.Remove(temp)
	return syncRoot(root)
}

func writeAndSync(f *os.File, raw []byte) error {
	if _, err := f.Write(raw); err != nil {
		return fmt.Errorf("local profile history: write: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("local profile history: sync: %w", err)
	}
	return nil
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

// loadRevision re-imports one revision file: regular and private file,
// size inside the codec bound, read through a bounded reader, then the
// strict codec import.
func loadRevision(root *os.Root, id RevisionID) (Profile, error) {
	name := id.fileName()
	info, err := root.Lstat(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Profile{}, fmt.Errorf("%w: %s", ErrUnknownRevision, id)
		}
		return Profile{}, fmt.Errorf("local profile history: revision %s: %w", id, err)
	}
	if err := checkRevisionInfo(id, info); err != nil {
		return Profile{}, err
	}
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Profile{}, fmt.Errorf("%w: %s", ErrUnknownRevision, id)
		}
		return Profile{}, fmt.Errorf("local profile history: revision %s: %w", id, err)
	}
	defer f.Close()
	// Re-check on the opened descriptor: the path can change in between.
	opened, err := f.Stat()
	if err != nil {
		return Profile{}, fmt.Errorf("local profile history: revision %s: %w", id, err)
	}
	if err := checkRevisionInfo(id, opened); err != nil {
		return Profile{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return Profile{}, fmt.Errorf("local profile history: reading revision %s: %w", id, err)
	}
	if len(raw) > MaxBytes {
		return Profile{}, fmt.Errorf("%w: revision %s larger than %d bytes", ErrStoreIntegrity, id, MaxBytes)
	}
	profile, err := Import(raw)
	if err != nil {
		return Profile{}, fmt.Errorf("%w: revision %s: %w", ErrStoreIntegrity, id, err)
	}
	return profile, nil
}

func checkRevisionInfo(id RevisionID, info os.FileInfo) error {
	if !privateRegularFile(info) {
		return fmt.Errorf("%w: the file for revision %s is not regular or private", ErrStoreIntegrity, id)
	}
	if info.Size() == 0 || info.Size() > MaxBytes {
		return fmt.Errorf("%w: size %d out of bounds for revision %s", ErrStoreIntegrity, info.Size(), id)
	}
	return nil
}

func privateRegularFile(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0 && stat.Uid == uint32(os.Geteuid())
}
