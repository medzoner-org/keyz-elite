package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"keyz-elite-400/internal/statedir"
)

// Whichever archive cannot be written, the backup stays pending and the watcher
// can still restore the lighting used before the game.
func TestGameLightingIsReleasedOnlyOnceEverythingIsArchived(t *testing.T) {
	for _, taken := range []string{"-0.json", "-game.json"} {
		t.Run(taken, func(t *testing.T) {
			_, s, dir := keepBench(t)
			now := time.Now()
			raw, err := json.Marshal(map[string]any{
				"format": "keyz-game-lighting-v1", "original": s.profile[:], "applied": s.profile[:], "confirmed": true,
			})
			if err != nil {
				t.Fatal(err)
			}
			game := filepath.Join(dir, "game-lighting.json")
			aside := filepath.Join(dir, "previous-lighting-"+now.Format("20060102-150405.000000000")+taken)
			for path, content := range map[string][]byte{game: raw, filepath.Join(dir, recoveryBackupName): nil, aside: nil} {
				if err := os.WriteFile(path, content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := setRecoveryAside(dir, now); err == nil || !statedir.RecoveryPending(dir) {
				t.Fatalf("backup no longer pending: %v", err)
			}
			if kept, err := os.ReadFile(game); err != nil || !bytes.Equal(kept, raw) {
				t.Fatalf("game lighting released too early: %v", err)
			}
			if err := setRecoveryAside(dir, now.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(game); !os.IsNotExist(err) || statedir.RecoveryPending(dir) {
				t.Fatalf("retry did not finish: %v", err)
			}
		})
	}
}
