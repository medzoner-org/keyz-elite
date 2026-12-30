//go:build windows || darwin

package main

import "testing"

func countDiscoveries(t *testing.T) *int {
	t.Helper()
	calls, previous := 0, discover
	discover = func() ([]string, error) { calls++; return nil, nil }
	t.Cleanup(func() { discover = previous })
	return &calls
}
