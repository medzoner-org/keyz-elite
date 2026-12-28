package main

// releaseGame has no game lighting to release: it is not supported on Windows.
func releaseGame(_, _ string, setAside func() error) error { return setAside() }
