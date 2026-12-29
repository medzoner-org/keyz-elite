package localprofile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keyz-elite-400/internal/privatefile"
)

func TestLibraryLifecycle(t *testing.T) {
	dir := privateLibraryDir(t)
	library := NewLibrary(dir)
	original := Profile{Name: "Desk", Effect: "breathe", Level: 40}
	first := mustEntry(t)(library.Create(original))
	if first.Revision.ID != 1 || first.Profile != original {
		t.Fatalf("created: %+v", first)
	}
	renamed := mustEntry(t)(NewLibrary(dir).Rename(first.ID, first.Revision.ID, "Evening"))
	saved := mustEntry(t)(library.Save(renamed.ID, renamed.Revision.ID, "static", 80))
	again := mustEntry(t)(library.Save(saved.ID, saved.Revision.ID, "static", 80))
	if saved != again || saved.Profile != (Profile{Name: "Evening", Effect: "static", Level: 80}) {
		t.Fatalf("saved: %+v, repeated: %+v", saved, again)
	}
	copy := mustEntry(t)(library.Duplicate(saved.ID, saved.Revision.ID, "Second"))
	if copy.ID == saved.ID || copy.Revision.ID != 1 || copy.Profile != (Profile{Name: "Second", Effect: "static", Level: 80}) {
		t.Fatalf("duplicated: %+v", copy)
	}
	restored := mustEntry(t)(library.Restore(saved.ID, saved.Revision.ID, first.Revision.ID))
	if restored.Profile != original || restored.Revision.ID != 4 {
		t.Fatalf("restored: %+v", restored)
	}
	history, err := library.History(first.ID)
	if err != nil || len(history) != 4 || history[0] != restored.Revision || history[3] != first.Revision {
		t.Fatalf("history: %+v, %v", history, err)
	}
	if err := library.Delete(first.ID, saved.Revision.ID); !errors.Is(err, ErrStaleProfile) {
		t.Fatalf("stale delete: %v", err)
	}
	if err := library.Delete(first.ID, restored.Revision.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := library.History(first.ID); !errors.Is(err, ErrUnknownProfile) {
		t.Fatalf("deleted history: %v", err)
	}
	entries, err := NewLibrary(dir).List()
	if err != nil || len(entries) != 1 || entries[0] != copy {
		t.Fatalf("persisted entries: %+v, %v", entries, err)
	}
}

func TestLibraryRejectsUnsafeIdentifiersAndSymlinks(t *testing.T) {
	dir := privateLibraryDir(t)
	outside := t.TempDir()
	library := NewLibrary(dir)
	id := ProfileID(strings.Repeat("A", profileIDLength))
	if err := os.Symlink(outside, filepath.Join(dir, string(id))); err != nil {
		t.Fatal(err)
	}
	if _, err := library.List(); !errors.Is(err, ErrStoreIntegrity) {
		t.Fatalf("list with symlink: %v", err)
	}
	if err := library.Delete(id, 1); !errors.Is(err, ErrUnsafeStore) {
		t.Fatalf("delete with symlink: %v", err)
	}
	if _, err := library.History("../outside"); !errors.Is(err, ErrUnknownProfile) {
		t.Fatalf("history with untrusted ID: %v", err)
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("outside directory changed: %v, %v", entries, err)
	}
}

func TestLibraryLimitsAndNonBlockingLock(t *testing.T) {
	dir := privateLibraryDir(t)
	library := NewLibrary(dir)
	for range MaxProfiles {
		mustEntry(t)(library.Create(Profile{Name: "Same name", Effect: "static", Level: 60}))
	}
	entries, err := library.List()
	if err != nil || len(entries) != MaxProfiles {
		t.Fatalf("listed %d profiles, %v", len(entries), err)
	}
	if _, err := library.Create(entries[0].Profile); !errors.Is(err, ErrProfileLimit) {
		t.Fatalf("full library: %v", err)
	}
	root, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := lockStore(root, privatefile.Exclusive)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := library.List(); !errors.Is(err, ErrBusy) {
		t.Fatalf("list under exclusive lock: %v", err)
	}
}

func TestLibraryKeepsHistoryWhenRestoreTargetIsUnknown(t *testing.T) {
	library := NewLibrary(privateLibraryDir(t))
	entry := mustEntry(t)(library.Create(Profile{Name: "Daily", Effect: "rainbow", Level: 20}))
	if _, err := library.Restore(entry.ID, entry.Revision.ID, 2); !errors.Is(err, ErrUnknownRevision) {
		t.Fatalf("restore nonexistent revision: %v", err)
	}
	history, err := library.History(entry.ID)
	if err != nil || len(history) != 1 || history[0] != entry.Revision {
		t.Fatalf("history after rejected restore: %+v, %v", history, err)
	}
}

func TestLibraryRecoversAnInterruptedPublication(t *testing.T) {
	dir := privateLibraryDir(t)
	profile := Profile{Name: "Staged", Effect: "static", Level: 0}
	stage := filepath.Join(dir, pendingName)
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	history, err := NewHistory(stage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.Append(profile); err != nil {
		t.Fatal(err)
	}
	library := NewLibrary(dir)
	if entries, err := library.List(); err != nil || len(entries) != 0 {
		t.Fatalf("interrupted publication is visible: %+v, %v", entries, err)
	}
	entry := mustEntry(t)(library.Create(Profile{Name: "New", Effect: "static", Level: 60}))
	if entry.Revision.ID != 1 {
		t.Fatalf("reused staged history: %+v", entry)
	}
	if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging directory remains: %v", err)
	}
}

func mustEntry(t *testing.T) func(Entry, error) Entry {
	t.Helper()
	return func(entry Entry, err error) Entry {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
}

func privateLibraryDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "profiles")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}
