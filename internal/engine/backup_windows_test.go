package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupUnderLongPath(t *testing.T) {
	baseline, _ := fixture()
	dir := filepath.Join(t.TempDir(), strings.Repeat("a", 150), strings.Repeat("b", 150))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "snapshot.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	if loaded, err := loadBackup(path); err != nil || loaded != baseline {
		t.Fatalf("backup round trip: %v", err)
	}
}
