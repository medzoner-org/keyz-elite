package macrolibrary

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"keyz-elite-400/internal/privatefile"
)

func privateStore(t *testing.T) Store {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "macros")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return NewStore(dir)
}

func TestStoreRejectsStaleWritesAcrossInstances(t *testing.T) {
	s := privateStore(t)
	other := NewStore(s.dir)
	initial, err := s.Load()
	if err != nil || initial.Revision != (Revision{}) || len(initial.Macros) != 0 {
		t.Fatalf("initial store: %v, %v", initial, err)
	}
	m, err := Decode(strings.NewReader(collectionMacro))
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Save(initial.Revision, []Macro{m})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := other.Load()
	if err != nil || loaded.Revision != first || len(loaded.Macros) != 1 || loaded.Macros[0].ID != m.ID {
		t.Fatalf("reopened store: %v, %v", loaded, err)
	}
	if _, err := other.Save(initial.Revision, nil); !errors.Is(err, ErrStale) {
		t.Fatalf("stale save: %v", err)
	}
	if _, err := other.Save(first, []Macro{m, m}); err == nil {
		t.Fatal("accepted invalid snapshot")
	}
	unchanged, err := s.Load()
	if err != nil || unchanged.Revision != first || len(unchanged.Macros) != 1 {
		t.Fatalf("failed writes changed snapshot: %v, %v", unchanged, err)
	}
	second, err := other.Save(first, nil)
	if err != nil || second == first {
		t.Fatalf("replace: %v", err)
	}
	empty, err := s.Load()
	if err != nil || empty.Revision != second || len(empty.Macros) != 0 {
		t.Fatalf("replacement store: %v, %v", empty, err)
	}
	if again, err := other.Save(second, nil); err != nil || again != second {
		t.Fatalf("no-op save: %v", err)
	}
}

func TestStoreRefusesConcurrentWriter(t *testing.T) {
	s := privateStore(t)
	root, lock, err := s.open(privatefile.Shared)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	defer lock.Close()
	if _, err := NewStore(s.dir).Save(Revision{}, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("write during read lease: %v", err)
	}
}

func TestStoreRefusesUnsafeOrCorruptSnapshots(t *testing.T) {
	for _, kind := range []string{"symlink", "wide permissions", "corrupt"} {
		t.Run(kind, func(t *testing.T) {
			if kind == "wide permissions" && runtime.GOOS == "windows" {
				t.Skip("Windows has no permission bits")
			}
			s := privateStore(t)
			path := filepath.Join(s.dir, snapshotName)
			const original = "invalid snapshot"
			target, mode := path, os.FileMode(0o600)
			switch kind {
			case "symlink":
				target = filepath.Join(t.TempDir(), "outside")
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			case "wide permissions":
				mode = 0o644
			}
			if err := os.WriteFile(target, []byte(original), mode); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Save(Revision{}, nil); err == nil {
				t.Fatal("unreadable snapshot was replaced")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != original {
				t.Fatalf("original changed: %q, %v", data, err)
			}
		})
	}
}

func TestStoreRejectsInRootAndDanglingSymlinks(t *testing.T) {
	for _, targetExists := range []bool{false, true} {
		s := privateStore(t)
		const name = "target.json"
		path := filepath.Join(s.dir, snapshotName)
		if targetExists {
			if _, err := s.Save(Revision{}, nil); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, filepath.Join(s.dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(name, path); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Load(); !errors.Is(err, ErrUnsafeStore) {
			t.Fatalf("load with symlink (target exists=%v): %v", targetExists, err)
		}
		if _, err := s.Save(Revision{}, nil); !errors.Is(err, ErrUnsafeStore) {
			t.Fatalf("save with symlink (target exists=%v): %v", targetExists, err)
		}
		if got, err := os.Readlink(path); err != nil || got != name {
			t.Fatalf("symlink replaced: %q, %v", got, err)
		}
	}
}

func TestStoreRejectsDirectorySymlinkAliases(t *testing.T) {
	s := privateStore(t)
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(s.dir, link); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	for _, path := range []string{link, link + sep, link + sep + "."} {
		if _, err := NewStore(path).Load(); !errors.Is(err, ErrUnsafeStore) {
			t.Fatalf("load through alias %q: %v", path, err)
		}
	}
}
