package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

type perKeySession struct {
	previewSession
	colors    int
	colorErr  error
	drawnLast keyz.Report
}

func (s *perKeySession) Send(ctx context.Context, report keyz.Report) error {
	if report[1] != 6 {
		return s.previewSession.Send(ctx, report)
	}
	s.colors++
	s.drawnLast = report
	return s.colorErr
}

func perKeyFixture(t *testing.T) (*Keyboard, *perKeySession, string) {
	t.Helper()
	t.Setenv(hidpolicy.Environment, "enabled")
	dir := t.TempDir()
	path := filepath.Join(dir, recoveryBackupName)
	s := &perKeySession{previewSession: previewSession{profile: keyz.Profile{10: 11, 11: 0x20, 0x38: 0xff, 0x39: 0xff, 78: 20, 0x5e: 20, 126: 0x5a, 127: 0xa5}}}
	s.connection = "per-key"
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		recovery: func() (string, error) { return path, nil },
		drawings: func() (*os.Root, error) { return os.OpenRoot(dir) },
	}
	k.AllowReplace()
	return k, s, dir
}

func drawingOf(color keyz.Color) keyz.Drawing {
	return keyz.Drawing{Background: keyz.Color{B: 255}, Keys: map[keyz.KeyID]keyz.Color{"k-a": color}}
}

func TestPerKeyResendKeepsFirstBackupAndUndoRestoresIt(t *testing.T) {
	k, s, dir := perKeyFixture(t)
	original := s.profile
	red, green := drawingOf(keyz.Color{R: 255}), drawingOf(keyz.Color{G: 255})
	if result, err := k.ApplyPerKey(red); err != nil || !result.Undoable || s.colors != 1 || s.writes != 1 {
		t.Fatalf("first drawing: %+v, %v", result, err)
	}
	backup, err := os.ReadFile(filepath.Join(dir, recoveryBackupName))
	if err != nil {
		t.Fatal(err)
	}
	if result, err := k.ApplyPerKey(green); err != nil || !result.Undoable || s.colors != 2 || s.writes != 1 {
		t.Fatalf("second drawing: %+v, %v", result, err)
	}
	if want, _ := green.Report(); s.drawnLast != want {
		t.Fatal("second drawing not sent")
	}
	if saved, err := os.ReadFile(filepath.Join(dir, recoveryBackupName)); err != nil || !bytes.Equal(saved, backup) {
		t.Fatalf("backup replaced: %v", err)
	}
	sent, err := k.SentDrawings()
	if err != nil || len(sent) != 2 || !sameDrawing(sent[0].Drawing, green) || !sameDrawing(sent[1].Drawing, red) {
		t.Fatalf("history: %+v, %v", sent, err)
	}
	s.connection = "reconnected"
	if _, err := k.ApplyPerKey(red); err != errLightingFailed || s.colors != 2 {
		t.Fatalf("resend after reconnection: %v", err)
	}
	s.connection = "per-key"
	if restored, err := k.UndoEffect(); err != nil || !restored || s.profile != original {
		t.Fatalf("undo: %t, %v", restored, err)
	}
}

func TestPerKeyRefusalsHappenBeforeAnyWrite(t *testing.T) {
	for name, tt := range map[string]struct {
		prepare func(*testing.T, *Keyboard, *perKeySession, string)
		drawing keyz.Drawing
		want    error
	}{
		"unknown key": {drawing: keyz.Drawing{Keys: map[keyz.KeyID]keyz.Color{"k-menu": {}}}, want: errLightingFailed},
		"policy":      {prepare: func(_ *testing.T, k *Keyboard, _ *perKeySession, _ string) { k.replaceAllowed.Store(false) }, want: errLightingFailed},
		"pending backup": {prepare: func(_ *testing.T, k *Keyboard, _ *perKeySession, _ string) {
			k.recovery = func() (string, error) { return "", errRecoveryPending }
		}, want: errLightingPending},
		"unreadable history": {prepare: func(t *testing.T, _ *Keyboard, _ *perKeySession, dir string) {
			if err := os.WriteFile(filepath.Join(dir, drawingHistoryName), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, want: errDrawingNotSaved},
		"unknown per-key brightness": {prepare: func(_ *testing.T, _ *Keyboard, s *perKeySession, _ string) { s.profile[0x5e] = 7 }, want: errLightingFailed},
		"unknown layout":             {prepare: func(_ *testing.T, _ *Keyboard, s *perKeySession, _ string) { s.profile[0x38] = 0 }, want: errLightingFailed},
	} {
		t.Run(name, func(t *testing.T) {
			k, s, dir := perKeyFixture(t)
			if tt.prepare != nil {
				tt.prepare(t, k, s, dir)
			}
			if _, err := k.ApplyPerKey(tt.drawing); err != tt.want || s.colors != 0 || s.writes != 0 {
				t.Fatalf("err %v, %d color and %d profile writes", err, s.colors, s.writes)
			}
			if _, err := os.Stat(filepath.Join(dir, recoveryBackupName)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("backup created before refusal: %v", err)
			}
		})
	}
}

func TestPerKeyFailedColorWriteKeepsProfileBackupAndDrawing(t *testing.T) {
	k, s, dir := perKeyFixture(t)
	original := s.profile
	s.colorErr = errors.New("link lost")
	if _, err := k.ApplyPerKey(drawingOf(keyz.Color{R: 255})); err != errLightingFailed || s.writes != 0 || s.profile != original {
		t.Fatalf("failed color write: %v, %d writes", err, s.writes)
	}
	if _, err := os.Stat(filepath.Join(dir, recoveryBackupName)); err != nil {
		t.Fatal(err)
	}
	if sent, err := k.SentDrawings(); err != nil || len(sent) != 1 {
		t.Fatalf("drawing lost: %v", err)
	}
}

func TestPerKeyAlreadyActiveHasNothingToUndo(t *testing.T) {
	k, s, dir := perKeyFixture(t)
	custom, err := s.profile.WithSelfDefine()
	if err != nil {
		t.Fatal(err)
	}
	s.profile = custom
	if result, err := k.ApplyPerKey(drawingOf(keyz.Color{R: 255})); err != nil || result.Undoable || s.colors != 1 || s.writes != 0 {
		t.Fatalf("%+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, recoveryBackupName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("needless backup: %v", err)
	}
}

func TestDrawingHistoryIsBoundedPrivateAndDeduplicated(t *testing.T) {
	k, _, dir := perKeyFixture(t)
	for i := range drawingHistoryLimit + 3 {
		for range 2 {
			if err := k.saveDrawing(drawingOf(keyz.Color{R: uint8(i)})); err != nil {
				t.Fatal(err)
			}
		}
	}
	sent, err := k.loadDrawings()
	if err != nil || len(sent) != drawingHistoryLimit || sent[0].Drawing.Keys["k-a"].R != drawingHistoryLimit+2 || sent[1].Drawing.Keys["k-a"].R != drawingHistoryLimit+1 {
		t.Fatalf("%d drawings, %v", len(sent), err)
	}
	path := filepath.Join(dir, drawingHistoryName)
	info, err := os.Stat(path)
	if err != nil || !private(info) {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	if runtime.GOOS == "windows" {
		return // It has no permission bits.
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := k.loadDrawings(); err == nil {
		t.Fatal("public history accepted")
	}
}
