package main

import "golang.org/x/sys/windows"

// releaseGame has no game lighting to release: it is not supported on Windows.
func releaseGame(_, _ string, setAside func() error) error { return setAside() }

// renameNew never replaces an existing file.
func renameNew(from, to string) error {
	source, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(source, target, windows.MOVEFILE_WRITE_THROUGH)
}
