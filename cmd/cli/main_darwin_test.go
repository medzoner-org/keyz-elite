package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

func TestOnlyLightingCanBeWritten(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	calls := countDiscoveries(t)
	saved := filepath.Join(t.TempDir(), "saved.json")
	if err := engine.SaveBackup(saved, keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		nil, {"status", "x"}, {"effect", "static", "missing"}, {"brightness", "101", saved}, {"debounce", "1", saved},
		{"keys"}, {"keys", "reset", acceptKeyLoss}, {"keys", "apply", acceptKeyLoss, saved}, {"games", "watch"}, {"preview", "static", saved},
	} {
		if err := run(context.Background(), args, io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	writes := [][]string{{"effect", "static", saved}, {"brightness", "40", saved}, {"restore", saved}}
	t.Setenv(hidpolicy.Environment, "read-only")
	for _, args := range writes {
		if err := run(context.Background(), args, io.Discard); !errors.Is(err, hidpolicy.ErrReadOnly) {
			t.Errorf("read-only %v: %v", args, err)
		}
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, args := range writes {
		_ = run(context.Background(), args, io.Discard) // No keyboard.
	}
	if *calls != len(writes) {
		t.Errorf("%d discoveries for %d writes", *calls, len(writes))
	}
}
