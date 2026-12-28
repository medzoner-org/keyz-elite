package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

func TestLightingAndStoredDataHaveSeparatePolicies(t *testing.T) {
	k := &Keyboard{}
	for _, tt := range []struct {
		optIn, mode       string
		lighting, replace bool
	}{
		{mode: "", lighting: true},
		{optIn: "0", mode: "enabled", lighting: true},
		{optIn: "1", mode: "enabled", lighting: true, replace: true},
		{optIn: "1", mode: "read-only"},
		{optIn: "1", mode: "off"},
		{optIn: "1", mode: "unknown"},
	} {
		t.Setenv(previewOptIn, "1")
		t.Setenv(replaceOptIn, tt.optIn)
		t.Setenv(hidpolicy.Environment, tt.mode)
		if k.CanApplyEffect() != tt.lighting || k.CanReplaceStored() != tt.replace {
			t.Errorf("%+v: lighting %t, replace %t", tt, k.CanApplyEffect(), k.CanReplaceStored())
		}
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	if _, err := k.applyEffect("static"); !errors.Is(err, hidpolicy.ErrReadOnly) {
		t.Fatalf("read-only guard: %v", err)
	}
}

func TestApplyDoesNotWriteWhenBackupCannotBeCreated(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	s := &previewSession{profile: keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20}}
	s.connection = "connexion-test"
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		recovery: func() (string, error) {
			return filepath.Join(t.TempDir(), "absent", recoveryBackupName), nil
		},
	}
	if changed, err := k.ApplyEffect("static"); err == nil || changed || s.writes != 0 {
		t.Fatalf("write without backup: changed %t, error %v, writes %d", changed, err, s.writes)
	}
}

func TestApplyBrightnessReportsSafePreWriteFailures(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name        string
		nodes       []string
		discoverErr error
		want        error
		expectOpen  bool
	}{
		{name: "device permission denied", nodes: []string{"/dev/hidraw7"}, want: errLightingAccess, expectOpen: true},
		{name: "discovery permission denied", discoverErr: &os.PathError{Op: "read", Path: "/sys/class/hidraw", Err: os.ErrPermission}, want: errLightingFailed},
		{name: "disconnected", want: errLightingNoKeyboard},
	} {
		t.Run(tt.name, func(t *testing.T) {
			backupPath := filepath.Join(t.TempDir(), recoveryBackupName)
			opened := false
			k := &Keyboard{
				discover: func() ([]string, error) { return tt.nodes, tt.discoverErr },
				open: func(context.Context, string) (keyboardSession, error) {
					opened = true
					return nil, &os.PathError{Op: "open", Path: "/dev/hidraw7", Err: os.ErrPermission}
				},
				recovery: func() (string, error) {
					return backupPath, nil
				},
			}
			changed, err := k.ApplyBrightness(60)
			if changed || err != tt.want || opened != tt.expectOpen {
				t.Fatalf("changed=%t opened=%t err=%v; want %v", changed, opened, err, tt.want)
			}
			if _, err := os.Stat(backupPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("pre-write failure created a backup: %v", err)
			}
		})
	}
}

func TestApplyBrightnessPreservesCurrentAndLegacyRecoveryFiles(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, name := range []string{recoveryBackupName, "preview-backup.json"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			dir, err := stateDirectory()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, name)
			original := []byte("pending recovery")
			if err := os.WriteFile(path, original, 0o600); err != nil {
				t.Fatal(err)
			}
			k := &Keyboard{
				recovery: recoveryPath,
				discover: func() ([]string, error) {
					t.Fatal("discovery reached with a pending backup")
					return nil, nil
				},
				open: func(context.Context, string) (keyboardSession, error) {
					t.Fatal("device opened with a pending backup")
					return nil, nil
				},
			}
			if changed, err := k.ApplyBrightness(60); changed || err != errLightingPending {
				t.Fatalf("changed=%t err=%v; want pending backup", changed, err)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(original, got) {
				t.Fatalf("pending backup modified: %v", err)
			}
		})
	}
}

func TestApplyBrightnessUsesGuardedLightingAndUndo(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	initial := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
	s := &previewSession{profile: initial}
	s.connection = "brightness-test"
	path := filepath.Join(t.TempDir(), recoveryBackupName)
	opens := 0
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open: func(context.Context, string) (keyboardSession, error) {
			opens++
			return s, nil
		},
		recovery: func() (string, error) { return path, nil },
	}
	for _, invalid := range []int{-1, 21, 101, 316} {
		if changed, err := k.ApplyBrightness(invalid); err == nil || changed || opens != 0 {
			t.Fatalf("invalid brightness %d reached the device: %t, %v", invalid, changed, err)
		}
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	if changed, err := k.ApplyBrightness(60); err != errLightingFailed || changed || opens != 0 {
		t.Fatalf("read-only brightness: %t, %v", changed, err)
	}
	t.Setenv(hidpolicy.Environment, "enabled")
	if changed, err := k.ApplyBrightness(100); err != nil || changed || s.writes != 0 {
		t.Fatalf("matching brightness: %t, %v", changed, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("matching brightness created a backup: %v", err)
	}
	s.afterSend = func() {
		if err := engine.CheckBackup(path); err != nil {
			t.Fatalf("write without a private backup: %v", err)
		}
	}
	expected := initial
	expected[78] = 12 // 60% for the currently active Neon Stream effect.
	if changed, err := k.ApplyBrightness(60); err != nil || !changed || s.writes != 1 || s.profile != expected {
		t.Fatalf("brightness write: %t, %v, %d writes", changed, err, s.writes)
	}
	if restored, err := k.UndoEffect(); err != nil || !restored || s.writes != 2 || s.profile != initial {
		t.Fatalf("brightness undo: %t, %v, %d writes", restored, err, s.writes)
	}

	s.writes = 0
	var savedBeforeWrite []byte
	s.afterSend = func() {
		var err error
		savedBeforeWrite, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s.profile[126] ^= 1
	}
	if changed, err := k.ApplyBrightness(60); err == nil || changed || s.writes != 1 || s.profile[78] != 12 {
		t.Fatalf("unexpected readback accepted: %t, %v, %d writes", changed, err, s.writes)
	}
	if k.applied != (appliedLighting{}) {
		t.Fatal("unconfirmed change created an undo receipt")
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, savedBeforeWrite) {
		t.Fatalf("unconfirmed change did not retain the original backup: %v", err)
	}
}

func TestApplyAndUndoAreBoundToOneConnectionAndProfile(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name        string
		reconnected bool
		modified    bool
		newBackup   bool
	}{
		{name: "exact profile"},
		{name: "other connection", reconnected: true},
		{name: "other current effect", modified: true},
		{name: "backup replaced", newBackup: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			initial := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
			s := &previewSession{profile: initial}
			s.connection = "connexion-test-1"
			path := filepath.Join(t.TempDir(), recoveryBackupName)
			k := &Keyboard{
				discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
				open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
				recovery: func() (string, error) { return path, nil },
			}
			s.afterSend = func() {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Fatal("no private backup before the write")
				}
			}
			if changed, err := k.applyEffect("static"); err != nil || !changed || s.writes != 1 || s.profile[10] != 1 {
				t.Fatalf("apply: changed %t, error %v, writes %d", changed, err, s.writes)
			}
			if tt.reconnected {
				s.connection = "connexion-test-2"
			}
			if tt.modified {
				s.profile[10] = 2
			}
			if tt.newBackup {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				p := initial
				p[78] = 16
				if err := engine.SaveBackup(path, p); err != nil {
					t.Fatal(err)
				}
			}
			err := k.undoEffect()
			_, backupErr := os.Stat(path)
			if tt.reconnected || tt.modified || tt.newBackup {
				if err == nil || backupErr != nil || s.writes != 1 {
					t.Fatalf("undo forbidden: error %v, backup %v, writes %d", err, backupErr, s.writes)
				}
				return
			}
			if err != nil || !errors.Is(backupErr, os.ErrNotExist) || s.writes != 2 || s.profile != initial {
				t.Fatalf("undo: error %v, backup %v, writes %d", err, backupErr, s.writes)
			}
		})
	}
}

func TestAdjustBrightnessKeepsOriginalBackupAndRefusesChangedDevice(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	initial := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
	s := &previewSession{profile: initial}
	s.connection = "continuing-brightness"
	path := filepath.Join(t.TempDir(), recoveryBackupName)
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		recovery: func() (string, error) { return path, nil },
	}
	if changed, err := k.AdjustBrightness(40); err == nil || changed || s.writes != 0 {
		t.Fatal("adjustment without a session receipt was not refused")
	}
	if changed, err := k.ApplyBrightness(60); err != nil || !changed {
		t.Fatalf("first brightness change: %t, %v", changed, err)
	}
	backup, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := k.AdjustBrightness(40); err != nil || !changed || s.profile[78] != 8 || s.writes != 2 {
		t.Fatalf("successive brightness: %t, %v, %d writes", changed, err, s.writes)
	}
	if changed, err := k.AdjustBrightness(40); err != nil || changed || s.writes != 2 {
		t.Fatalf("no-op adjustment: %t, %v, %d writes", changed, err, s.writes)
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, backup) {
		t.Fatalf("original backup replaced: %v", err)
	}
	s.connection = "different-connection"
	if changed, err := k.AdjustBrightness(20); err == nil || changed || s.writes != 2 {
		t.Fatal("adjustment on a different connection was not refused")
	}
	s.connection = "continuing-brightness"
	s.profile[126] ^= 1
	if changed, err := k.AdjustBrightness(20); err == nil || changed || s.writes != 2 {
		t.Fatal("adjustment after an external profile change was not refused")
	}
	s.profile[126] ^= 1
	if restored, err := k.UndoEffect(); err != nil || !restored || s.profile != initial || s.writes != 3 {
		t.Fatalf("restore first baseline: %t, %v, %d writes", restored, err, s.writes)
	}
}

type brightnessFailureSession struct {
	previewSession
	failAfterWrite bool
	changeProfile  bool
}

func (s *brightnessFailureSession) Send(ctx context.Context, report keyz.Report) error {
	if err := s.previewSession.Send(ctx, report); err != nil {
		return err
	}
	if report[1] != 4 || !s.failAfterWrite {
		return nil
	}
	s.failAfterWrite = false
	if s.changeProfile {
		s.profile[126] ^= 1
	}
	return errors.New("fixture write reached device but returned an error")
}

func TestAdjustBrightnessRollsBackOnlyAnExpectedWrite(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name       string
		thirdParty bool
	}{
		{name: "expected target can be rolled back"},
		{name: "third profile must not be overwritten", thirdParty: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
			s := &brightnessFailureSession{
				previewSession: previewSession{profile: original},
				changeProfile:  tt.thirdParty,
			}
			s.connection = "continuing-brightness"
			path := filepath.Join(t.TempDir(), recoveryBackupName)
			k := &Keyboard{
				discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
				open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
				recovery: func() (string, error) { return path, nil },
			}
			if changed, err := k.ApplyBrightness(60); err != nil || !changed {
				t.Fatalf("first brightness change: %t, %v", changed, err)
			}
			backup, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			last := k.applied.target
			s.failAfterWrite = true
			if changed, err := k.AdjustBrightness(40); err == nil || changed || k.applied.target != last {
				t.Fatalf("failed adjustment changed the receipt: %t, %v", changed, err)
			}
			if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, backup) {
				t.Fatalf("original backup replaced: %v", err)
			}
			if tt.thirdParty {
				unexpected := last
				unexpected[78] = 8
				unexpected[126] ^= 1
				if restored, err := k.UndoEffect(); err == nil || restored || s.writes != 2 || s.profile != unexpected {
					t.Fatalf("third profile overwritten: %t, %v, %d writes", restored, err, s.writes)
				}
				return
			}
			if s.writes != 3 || s.profile != last {
				t.Fatal("failed adjustment did not restore the last verified brightness")
			}
			if restored, err := k.UndoEffect(); err != nil || !restored || s.writes != 4 || s.profile != original {
				t.Fatalf("restore original: %t, %v, %d writes", restored, err, s.writes)
			}
		})
	}
}
