package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

type previewSession struct {
	readOnlySession
	profile   keyz.Profile
	writes    int
	afterSend func()
}

func (s *previewSession) Send(ctx context.Context, report keyz.Report) error {
	if report[1] != 4 {
		return s.readOnlySession.Send(ctx, report)
	}
	copy(s.profile[:], report[8:136])
	s.writes++
	if s.writes == 1 && s.afterSend != nil {
		s.afterSend()
	}
	return nil
}

func (s *previewSession) Receive(ctx context.Context) ([]byte, error) {
	if s.last != keyz.ProfileQuery().Report() {
		return s.readOnlySession.Receive(ctx)
	}
	return append(append([]byte(nil), s.last[:8]...), s.profile[:]...), nil
}

func TestNativePreviewPolicyFailsBeforeDiscovery(t *testing.T) {
	for _, tt := range []struct {
		optIn, mode string
	}{
		{optIn: "", mode: "enabled"},
		{optIn: "1", mode: "read-only"},
		{optIn: "1", mode: "off"},
		{optIn: "1", mode: "unknown"},
	} {
		t.Run(fmt.Sprintf("%s/%s", tt.optIn, tt.mode), func(t *testing.T) {
			t.Setenv(previewOptIn, tt.optIn)
			t.Setenv(hidpolicy.Environment, tt.mode)
			k := &Keyboard{}
			if k.CanPreview() {
				t.Fatal("preview reported available")
			}
			if _, err := k.PreviewEffect("static"); err == nil {
				t.Fatal("preview not blocked")
			}
		})
	}
}

func TestNativePreviewCancelRestoresAndConflictKeepsBackup(t *testing.T) {
	t.Setenv(previewOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name     string
		conflict bool
	}{
		{name: "cancel"},
		{name: "external modification", conflict: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			initial := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
			s := &previewSession{profile: initial}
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
				if _, err := k.PreviewEffect("breathe"); err == nil {
					t.Fatal("second preview accepted")
				}
				if tt.conflict {
					s.profile[3] = 1
					return
				}
				if !k.CancelPreview() {
					t.Fatal("no preview to cancel")
				}
			}
			result, err := k.PreviewEffect("static")
			if !s.closed || k.CancelPreview() {
				t.Fatal("session not released")
			}
			_, backupErr := os.Stat(path)
			if tt.conflict {
				if err == nil || result != "" || backupErr != nil || s.writes != 1 || s.profile[3] != 1 {
					t.Fatalf("conflict: state %q, error %v, backup %v, writes %d", result, err, backupErr, s.writes)
				}
				return
			}
			if err != nil || result != previewCancelled || !errors.Is(backupErr, os.ErrNotExist) ||
				s.writes != 2 || s.profile != initial {
				t.Fatalf("cancel: state %q, error %v, backup %v, writes %d", result, err, backupErr, s.writes)
			}
		})
	}
}

func TestRecoveryPathRefusesExistingBackup(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := recoveryPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("à conserver"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := recoveryPath(); err == nil {
		t.Fatal("an existing recovery backup must not be reused")
	}
}

func TestSignalWaitsForPreviewAndRejectsLateCalls(t *testing.T) {
	k := &Keyboard{}
	ctx, finish, err := k.beginPreview()
	if err != nil {
		t.Fatal(err)
	}
	signals, stop := context.WithCancel(t.Context())
	defer stop()
	appDone := make(chan struct{})
	defer close(appDone)
	quit := make(chan struct{})
	go quitOnSignal(signals, appDone, stop, k, func() { close(quit) })
	stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the signal did not cancel the preview")
	}
	select {
	case <-quit:
		t.Fatal("the window exited before the session was released")
	default:
	}
	finish()
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Fatal("close is still blocked after release")
	}
	if _, _, err := k.beginPreview(); err == nil {
		t.Fatal("a late call must not start after the close request")
	}
}

func TestClosingWithoutPreviewRejectsLateCalls(t *testing.T) {
	k := &Keyboard{}
	if pending := k.requestClose(); pending != nil {
		t.Fatal("a missing session must not block closing")
	}
	if _, _, err := k.beginPreview(); err == nil {
		t.Fatal("new preview accepted while closing")
	}
}
