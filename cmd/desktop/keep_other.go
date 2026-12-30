//go:build windows || darwin

package main

// releaseGame has no game lighting to release: it is only supported on Linux.
func releaseGame(_, _ string, setAside func() error) error { return setAside() }
