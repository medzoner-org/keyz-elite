//go:build windows || darwin

package main

import (
	"context"
	"errors"
	"io"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func TestOtherCommandsNeverReachTheKeyboard(t *testing.T) {
	calls := countDiscoveries(t)
	for _, args := range [][]string{
		nil, {"effect"}, {"status", "x"}, {"effect", "wave", "b"}, {"brightness", "101", "b"}, {"restore", "missing"},
		{"brightness", "40", "missing"}, {"backup"}, {"keys"}, {"keys", "reset"}, {"keys", "apply", acceptKeyLoss, "missing"}, {"games", "watch"}, {"debounce", "1", "b"}, {"preview", "static", "b"},
	} {
		if err := run(context.Background(), args, io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
}

func TestPolicyStopsAccess(t *testing.T) {
	calls := countDiscoveries(t)
	t.Setenv(hidpolicy.Environment, "off")
	if err := run(context.Background(), []string{"status"}, io.Discard); !errors.Is(err, hidpolicy.ErrDisabled) {
		t.Error(err)
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	for _, args := range [][]string{{"effect", "static", "b"}, {"brightness", "40", "b"}, {"restore", "b"}, {"keys", "reset", acceptKeyLoss}} {
		if err := run(context.Background(), args, io.Discard); !errors.Is(err, hidpolicy.ErrReadOnly) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
}

func countDiscoveries(t *testing.T) *int {
	t.Helper()
	calls, previous := 0, discover
	discover = func() ([]string, error) { calls++; return nil, nil }
	t.Cleanup(func() { discover = previous })
	return &calls
}
