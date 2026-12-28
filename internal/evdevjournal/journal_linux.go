// Package evdevjournal stores the recovery journal of one evdev remap attempt
// on Linux, before the first write. The journal is the durable record another
// process reads to check the original values after a crash. This package never
// opens a device; the caller owns identification, restoration and verification.
//
// The contract is deliberately narrow: a single version, one unresolved
// attempt at a time, a 0700 root owned by the current user, a 0600 file
// published by exclusive hard link with the file and the directory synced
// before success, and no removal of a journal this package cannot read. It
// never opens a device and never decides anything from the record: the caller
// owns identification and restoration.
package evdevjournal

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/inputplan"
)

const (
	format = "keyz-evdev-recovery-v1"
	// maxBytes bounds the whole document; the strict decoder refuses anything
	// larger instead of reading it.
	maxBytes = 4096
	// maxInstance bounds the opaque proof kept in the document.
	maxInstance  = 128
	maxInterface = 64
	rootPerm     = 0o700
	filePerm     = 0o600
	// referenceScan is the only scancode this journal may describe: HID usage
	// 0x070039 (Caps Lock) on the tested wired keyboard.
	referenceScan = inputplan.ScanCode(0x70039)
	tempPrefix    = ".keyz-recovery-"
)

var (
	// ErrUnresolved reports an existing journal: only one attempt may stay
	// unresolved. Creating a new journal never replaces or removes it.
	ErrUnresolved = errors.New("an unresolved recovery journal already exists")
	// ErrInvalid reports a journal that does not match the strict v1 contract.
	ErrInvalid = errors.New("invalid recovery journal")
	// ErrUnsafe reports a location that is not a private directory owned by
	// the current user.
	ErrUnsafe = errors.New("unsafe recovery journal location")
)

// InstanceID is the opaque proof of the verified keyboard instance and of the
// startup cycle that is about to attempt a change. The application supplies
// it: this package never derives it from a reusable eventN number, never
// interprets it, and never uses it to build a path or to choose a device.
type InstanceID string

// Entry is the whole journal: the opaque instance proof and the typed plan
// that was about to be applied.
type Entry struct {
	Instance InstanceID          `json:"instance"`
	Plan     inputplan.RemapPlan `json:"plan"`
}

// document is the on-disk shape of the journal. The plan stays raw so the
// reader can enforce its exact shape before it becomes a typed plan.
type document struct {
	Format   string          `json:"format"`
	Instance InstanceID      `json:"instance"`
	Plan     json.RawMessage `json:"plan"`
}

// planDocument is the only accepted plan shape: one scancode and exactly two
// interface changes, decoded as a slice so a longer array is refused instead
// of being silently truncated by the JSON decoder.
type planDocument struct {
	ScanCode inputplan.ScanCode      `json:"scan_code"`
	Changes  []inputplan.RemapChange `json:"changes"`
}

// Create publishes the journal for one attempt and refuses to replace any
// existing path. The record is written to a private temporary file, synced,
// hard-linked into place and the directory is synced before Create returns;
// a failed link or an existing path leaves the previous journal untouched.
// Publication never removes a published journal, including on error.
func Create(path string, instance InstanceID, plan inputplan.RemapPlan) (err error) {
	lease, err := Acquire(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	return lease.Create(filepath.Base(path), instance, plan)
}

func (l *Lease) Create(name string, instance InstanceID, plan inputplan.RemapPlan) error {
	if err := validateInstance(instance); err != nil {
		return err
	}
	if err := validatePlan(plan); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.check(name); err != nil {
		return err
	}
	root := l.root
	_, statErr := root.Lstat(name)
	if statErr == nil {
		return ErrUnresolved
	}
	if !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("evdev recovery journal: %w", statErr)
	}
	raw, err := encode(instance, plan)
	if err != nil {
		return err
	}
	if err := publish(root, name, raw); err != nil {
		return err
	}
	return syncRoot(root)
}

// Load reads one published journal without following a symbolic link and
// without modifying the file. A missing, unsafe, oversized, corrupt or
// out-of-contract journal returns an error; this package never removes or
// repairs a journal it cannot read.
func Load(path string) (Entry, error) {
	name := filepath.Base(path)
	root, err := openRoot(filepath.Dir(path))
	if err != nil {
		return Entry{}, err
	}
	defer root.Close()
	return loadAt(root, name)
}

func openJournal(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, fmt.Errorf("evdev recovery journal: %w", err)
	}
	if err := checkFileInfo(info); err != nil {
		return nil, nil, err
	}
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("evdev recovery journal: %w", err)
	}
	// Re-check on the opened descriptor: the path can change in between.
	opened, err := f.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	if !os.SameFile(info, opened) {
		return nil, nil, errors.Join(ErrUnsafe, f.Close())
	}
	if err := checkFileInfo(opened); err != nil {
		return nil, nil, errors.Join(err, f.Close())
	}
	return f, opened, nil
}

func loadAt(root *os.Root, name string) (Entry, error) {
	f, _, err := openJournal(root, name)
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	return readJournal(f)
}

func readJournal(f *os.File) (Entry, error) {
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return Entry{}, fmt.Errorf("evdev recovery journal: %w", err)
	}
	if len(raw) > maxBytes {
		return Entry{}, fmt.Errorf("%w: journal larger than %d bytes", ErrInvalid, maxBytes)
	}
	return decode(raw)
}

// openRoot resolves dir and re-checks its invariants on every operation: no
// symbolic link on the root itself, then a private directory owned by the
// current user, confined by os.Root.
func openRoot(dir string) (*os.Root, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("evdev recovery journal: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: %q is a symbolic link", ErrUnsafe, dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("evdev recovery journal: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func checkRoot(root *os.Root) error {
	info, err := root.Lstat(".")
	if err != nil {
		return fmt.Errorf("evdev recovery journal: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != rootPerm || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%w: the journal root must be a 0700 directory owned by the current user", ErrUnsafe)
	}
	return nil
}

func checkFileInfo(info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || info.Mode().Perm() != filePerm || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%w: the journal must be a 0600 regular file owned by the current user", ErrInvalid)
	}
	if info.Size() == 0 || info.Size() > maxBytes {
		return fmt.Errorf("%w: journal size %d out of bounds", ErrInvalid, info.Size())
	}
	return nil
}

// encode bounds the document before anything is written to disk.
func encode(instance InstanceID, plan inputplan.RemapPlan) ([]byte, error) {
	rawPlan, err := json.Marshal(plan)
	if err != nil {
		return nil, fmt.Errorf("%w: encoding the plan: %v", ErrInvalid, err)
	}
	doc := document{Format: format, Instance: instance, Plan: rawPlan}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(doc); err != nil {
		return nil, fmt.Errorf("%w: encoding the journal: %v", ErrInvalid, err)
	}
	if buf.Len() > maxBytes {
		return nil, fmt.Errorf("%w: journal larger than %d bytes", ErrInvalid, maxBytes)
	}
	return buf.Bytes(), nil
}

// decode applies the strict v1 contract: exactly one JSON object, no unknown
// field anywhere, the expected format, then the instance and plan checks.
func decode(raw []byte) (Entry, error) {
	decoder := newDecoder(bytes.NewReader(raw))
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return Entry{}, fmt.Errorf("%w: decoding the journal: %v", ErrInvalid, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Entry{}, fmt.Errorf("%w: trailing data after the journal", ErrInvalid)
	}
	if doc.Format != format {
		return Entry{}, fmt.Errorf("%w: unexpected format %q", ErrInvalid, doc.Format)
	}
	if err := validateInstance(doc.Instance); err != nil {
		return Entry{}, err
	}
	plan, err := decodePlan(doc.Plan)
	if err != nil {
		return Entry{}, err
	}
	return Entry{Instance: doc.Instance, Plan: plan}, nil
}

func newDecoder(raw io.Reader) *json.Decoder {
	decoder := json.NewDecoder(raw)
	decoder.DisallowUnknownFields()
	return decoder
}

func decodePlan(raw json.RawMessage) (inputplan.RemapPlan, error) {
	decoder := newDecoder(bytes.NewReader(raw))
	var shape planDocument
	if err := decoder.Decode(&shape); err != nil {
		return inputplan.RemapPlan{}, fmt.Errorf("%w: decoding the plan: %v", ErrInvalid, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return inputplan.RemapPlan{}, fmt.Errorf("%w: trailing data after the plan", ErrInvalid)
	}
	if len(shape.Changes) != 2 {
		return inputplan.RemapPlan{}, fmt.Errorf("%w: the plan must describe exactly two interfaces", ErrInvalid)
	}
	plan := inputplan.RemapPlan{
		ScanCode: shape.ScanCode,
		Changes:  [2]inputplan.RemapChange{shape.Changes[0], shape.Changes[1]},
	}
	if err := validatePlan(plan); err != nil {
		return inputplan.RemapPlan{}, err
	}
	return plan, nil
}

func validateInstance(instance InstanceID) error {
	if !validIdentifier(string(instance), maxInstance) {
		return fmt.Errorf("%w: invalid instance proof", ErrInvalid)
	}
	return nil
}

func validIdentifier(value string, maxLength int) bool {
	if value == "" || len(value) > maxLength || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r > 0x7e || r == '/' {
			return false
		}
	}
	return true
}

// validatePlan keeps the journal limited to the single reference change of
// ADR 0003: the Caps Lock scancode mapped to F5 on two distinct interfaces.
func validatePlan(plan inputplan.RemapPlan) error {
	if plan.ScanCode != referenceScan {
		return fmt.Errorf("%w: unsupported scancode %#x", ErrInvalid, plan.ScanCode)
	}
	seen := make(map[inputplan.InterfaceID]struct{}, len(plan.Changes))
	for i, change := range plan.Changes {
		if !validIdentifier(string(change.Interface), maxInterface) {
			return fmt.Errorf("%w: change %d has an invalid interface identifier", ErrInvalid, i+1)
		}
		if _, duplicate := seen[change.Interface]; duplicate {
			return fmt.Errorf("%w: change %d repeats an interface", ErrInvalid, i+1)
		}
		seen[change.Interface] = struct{}{}
		if change.Before != inputplan.KeyCapsLock || change.After != inputplan.KeyF5 {
			return fmt.Errorf("%w: change %d must map Caps Lock to F5", ErrInvalid, i+1)
		}
	}
	return nil
}

// createTemp allocates one exclusive name inside the private root. The random
// suffix keeps concurrent attempts from colliding on the temporary file, so
// they collide on the journal name instead and report ErrUnresolved.
func createTemp(root *os.Root) (*os.File, string, error) {
	var suffix [8]byte
	for attempt := 0; attempt < 5; attempt++ {
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, "", fmt.Errorf("evdev recovery journal: temporary file: %w", err)
		}
		name := fmt.Sprintf("%s%x.tmp", tempPrefix, suffix)
		f, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW|unix.O_NONBLOCK, filePerm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", fmt.Errorf("evdev recovery journal: temporary file: %w", err)
		}
		// The mode passed to OpenFile is filtered by the umask; pin the exact
		// 0600 the reader requires.
		if err := f.Chmod(filePerm); err != nil {
			return nil, "", errors.Join(fmt.Errorf("evdev recovery journal: temporary file: %w", err), f.Close())
		}
		return f, name, nil
	}
	return nil, "", errors.New("evdev recovery journal: no free temporary name")
}

// publish writes the record to a private temporary file, syncs it, then
// hard-links it to the final name: Link refuses to replace an existing path,
// which is what keeps one unresolved attempt per journal.
func publish(root *os.Root, name string, raw []byte) error {
	f, temp, err := createTemp(root)
	if err != nil {
		return err
	}
	if err := writeAndSync(f, raw); err != nil {
		return errors.Join(err, f.Close(), root.Remove(temp))
	}
	if err := f.Close(); err != nil {
		return errors.Join(fmt.Errorf("evdev recovery journal: close: %w", err), root.Remove(temp))
	}
	if err := root.Link(temp, name); err != nil {
		removeErr := root.Remove(temp)
		if errors.Is(err, fs.ErrExist) {
			return errors.Join(ErrUnresolved, removeErr)
		}
		return errors.Join(fmt.Errorf("evdev recovery journal: publish: %w", err), removeErr)
	}
	// A leftover temporary file after a failed removal is harmless: it is
	// never read, unlike the published journal, which is never cleaned up.
	_ = root.Remove(temp)
	return nil
}

func writeAndSync(f *os.File, raw []byte) error {
	if _, err := f.Write(raw); err != nil {
		return fmt.Errorf("evdev recovery journal: write: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("evdev recovery journal: sync: %w", err)
	}
	return nil
}

// syncRoot confirms the publication on disk, as SaveBackup does for a
// recovery snapshot.
func syncRoot(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("evdev recovery journal: persistence not confirmed: %w", err)
	}
	if err := dir.Sync(); err != nil {
		return errors.Join(fmt.Errorf("evdev recovery journal: persistence not confirmed: %w", err), dir.Close())
	}
	return dir.Close()
}
