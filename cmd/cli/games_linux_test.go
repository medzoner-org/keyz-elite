package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/hidpolicy"
)

func TestGamesWatchChecksEverythingBeforeTheDevice(t *testing.T) {
	stubDiscover(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "games.json")
	for _, args := range [][]string{{"games"}, {"games", "watch"}, {"games", "watch", "-"}, {"games", "watch", path}, {"games", "running", "x"}} {
		if err := run(t.Context(), args, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if err := unix.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"games", "watch", path}, io.Discard); err == nil {
		t.Fatal("FIFO accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"format":"keyz-games-v1","games":{"70":"static"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	if err := run(t.Context(), []string{"games", "watch", path}, io.Discard); !errors.Is(err, hidpolicy.ErrReadOnly) {
		t.Fatal(err)
	}
	if budgetFor([]string{"games", "watch", path}) != 0 || budgetFor([]string{"games", "running"}) != ioBudget {
		t.Fatal("unexpected budget")
	}
}
