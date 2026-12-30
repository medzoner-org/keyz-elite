package main

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

func TestOnlyReadsReachTheKeyboard(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	calls := countDiscoveries(t)
	saved := filepath.Join(t.TempDir(), "saved.json")
	if err := engine.SaveBackup(saved, keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		nil, {"status", "x"}, {"effect", "static", saved}, {"brightness", "40", saved}, {"restore", saved},
		{"keys"}, {"keys", "reset", acceptKeyLoss}, {"keys", "apply", acceptKeyLoss, saved}, {"games", "watch"}, {"preview", "static", saved},
	} {
		if err := run(context.Background(), args, io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if *calls != 0 {
		t.Errorf("%d discoveries", *calls)
	}
	if err := run(context.Background(), []string{"discover"}, io.Discard); err != nil || *calls != 1 {
		t.Errorf("discover: %v, %d discoveries", err, *calls)
	}
}
