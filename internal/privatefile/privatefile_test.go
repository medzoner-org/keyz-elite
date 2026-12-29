package privatefile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func openRoot(t *testing.T) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root, dir
}

func TestReplaceThenRead(t *testing.T) {
	root, dir := openRoot(t)
	if _, err := Read(root, "a.json", 10); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	for _, content := range []string{"first", "second"} {
		if err := Replace(root, "a.json", []byte(content)); err != nil {
			t.Fatal(err)
		}
		if raw, err := Read(root, "a.json", int64(len(content))); err != nil || string(raw) != content {
			t.Fatalf("read %q, %v", raw, err)
		}
	}
	if _, err := Read(root, "a.json", 5); err == nil {
		t.Error("oversized file accepted")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("leftover files: %v, %v", entries, err)
	}
}

func TestLinksAreRefused(t *testing.T) {
	root, dir := openRoot(t)
	if err := Replace(root, "target", nil); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"inside": "target", "dangling": "missing"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skipf("links unavailable: %v", err)
		}
		if _, err := Read(root, name, 10); !errors.Is(err, ErrUnsafe) {
			t.Errorf("%s link read: %v", name, err)
		}
		if _, err := Lock(root, name, Shared); !errors.Is(err, ErrUnsafe) {
			t.Errorf("%s link locked: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("link target created: %v", err)
	}
}

func TestLock(t *testing.T) {
	root, _ := openRoot(t)
	first, err := Lock(root, "lock", Shared)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Lock(root, "lock", Shared)
	if err != nil {
		t.Fatalf("two readers: %v", err)
	}
	if _, err := Lock(root, "lock", Exclusive); !errors.Is(err, ErrBusy) {
		t.Errorf("writer during a read: %v", err)
	}
	if err := errors.Join(first.Close(), second.Close()); err != nil {
		t.Fatal(err)
	}
	writer, err := Lock(root, "lock", Exclusive)
	if err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	_ = writer.Close()
}
