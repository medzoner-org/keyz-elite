package main

import (
	"os"
	"runtime"
	"testing"
)

// useStateHome keeps a test away from the real recovery backup on every system.
func useStateHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("LocalAppData", dir)
}

// private is not checked on Windows, which has no permission bits.
func private(info os.FileInfo) bool {
	return runtime.GOOS == "windows" || info.Mode().Perm() == 0o600
}
