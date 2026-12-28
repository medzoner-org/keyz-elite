package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/statedir"
)

func keepBench(t *testing.T) (*Keyboard, *previewSession, string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv(hidpolicy.Environment, "enabled")
	dir, err := stateDirectory()
	if err != nil {
		t.Fatal(err)
	}
	s := &previewSession{profile: keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 0x3a: 20, 0x3c: 20, 78: 20, 126: 0x5a, 127: 0xa5}}
	s.connection = "test"
	return &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		recovery: recoveryPath,
	}, s, dir
}

func previousLightings(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "previous-lighting-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestKeptLightingAllowsAnotherChange(t *testing.T) {
	k, s, dir := keepBench(t)
	for i, effect := range []string{"static", "breathe"} {
		if changed, err := k.ApplyEffect(effect); err != nil || !changed {
			t.Fatalf("%s: %t, %v", effect, changed, err)
		}
		shown, writes := s.profile, s.writes
		if kept, err := k.KeepLighting(); err != nil || !kept {
			t.Fatal(err)
		}
		if s.profile != shown || s.writes != writes {
			t.Fatal("keeping the lighting wrote to the keyboard")
		}
		if statedir.RecoveryPending(dir) || len(previousLightings(t, dir)) != i+1 {
			t.Fatal("backup still pending or lost")
		}
		if _, err := k.UndoEffect(); err == nil {
			t.Fatal("undo still possible")
		}
	}
}

func TestKeepResolvesBackupsOfAnEarlierSession(t *testing.T) {
	k, _, dir := keepBench(t)
	want := []byte("earlier")
	for _, name := range statedir.RecoveryNames() {
		if err := os.WriteFile(filepath.Join(dir, name), want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := k.KeepLighting(); err != nil {
		t.Fatal(err)
	}
	files := previousLightings(t, dir)
	if statedir.RecoveryPending(dir) || len(files) != len(statedir.RecoveryNames()) {
		t.Fatal(files)
	}
	for _, file := range files {
		if raw, err := os.ReadFile(file); err != nil || !bytes.Equal(raw, want) {
			t.Fatalf("%q, %v", raw, err)
		}
	}
}

func TestBackupStaysPendingWhenTheLightingIsNotVerified(t *testing.T) {
	for name, breakIt := range map[string]func(*testing.T, *Keyboard, *previewSession){
		"unknown lighting": func(_ *testing.T, _ *Keyboard, s *previewSession) { s.profile[10] = 0xee },
		"no keyboard": func(_ *testing.T, k *Keyboard, _ *previewSession) {
			k.discover = func() ([]string, error) { return nil, nil }
		},
		"disabled": func(t *testing.T, _ *Keyboard, _ *previewSession) { t.Setenv(hidpolicy.Environment, "off") },
	} {
		t.Run(name, func(t *testing.T) {
			k, s, dir := keepBench(t)
			if err := os.WriteFile(filepath.Join(dir, recoveryBackupName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			breakIt(t, k, s)
			if _, err := k.KeepLighting(); err == nil || !statedir.RecoveryPending(dir) {
				t.Fatalf("backup set aside: %v", err)
			}
		})
	}
}

func TestSettingAsideNeverReplacesAnOlderBackup(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	path := filepath.Join(dir, recoveryBackupName)
	for i, content := range []string{"first", "second"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := setRecoveryAside(dir, now); (err == nil) != (i == 0) {
			t.Fatalf("%s: %v", content, err)
		}
	}
	files := previousLightings(t, dir)
	if len(files) != 1 || !statedir.RecoveryPending(dir) {
		t.Fatal(files)
	}
	if raw, err := os.ReadFile(files[0]); err != nil || string(raw) != "first" {
		t.Fatalf("%q, %v", raw, err)
	}
}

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
