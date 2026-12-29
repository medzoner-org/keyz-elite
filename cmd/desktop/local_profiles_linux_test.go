package main

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLocalProfilesImportNeverWaitsOnAPipe(t *testing.T) {
	useStateHome(t)
	pipe := filepath.Join(t.TempDir(), "pipe.json")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	binding := &LocalProfiles{library: desktopProfileLibrary, openPath: func() (string, error) { return pipe, nil }}
	done := make(chan error, 1)
	go func() {
		_, err := binding.Import()
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("pipe accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("import waits on a pipe")
	}
}
