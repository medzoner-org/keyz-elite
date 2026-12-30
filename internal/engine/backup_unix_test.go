//go:build unix

package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupIsPrivate(t *testing.T) {
	t.Parallel()
	baseline, _ := fixture()
	path := filepath.Join(t.TempDir(), "snapshot.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions %o", info.Mode().Perm())
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadBackup(path); err == nil {
		t.Fatal("accepted a non-private file")
	}
}
