package main

import (
	"context"
	"errors"
	"io"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func countDiscoveries(t *testing.T) *int {
	t.Helper()
	calls, previous := 0, discover
	discover = func() ([]string, error) { calls++; return nil, nil }
	t.Cleanup(func() { discover = previous })
	return &calls
}

func TestOtherCommandsNeverReachTheKeyboard(t *testing.T) {
	calls := countDiscoveries(t)
	for _, args := range [][]string{nil, {"effect"}, {"effect", "wave", "b"}, {"restore", "b"}, {"backup"}, {"keys"}, {"status", "x"}} {
		if err := run(context.Background(), args, io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
}

func TestPolicyStopsReads(t *testing.T) {
	calls := countDiscoveries(t)
	t.Setenv(hidpolicy.Environment, "off")
	if err := run(context.Background(), []string{"status"}, io.Discard); !errors.Is(err, hidpolicy.ErrDisabled) {
		t.Error(err)
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
}
