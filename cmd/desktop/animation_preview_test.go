package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

// animationProfile builds a valid profile for one effect with the Neon
// Stream animation byte at its fixed offset.
func animationProfile(effect, animation byte) keyz.Profile {
	p := keyz.Profile{10: effect, 0x38: 0xff, 0x39: 0xff, 126: 0x5a, 127: 0xa5}
	p[0x3a+2*(int(effect)-1)] = 20
	p[0x4f] = animation
	return p
}

func animationKeyboard(s *previewSession, path string) *Keyboard {
	return &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		recovery: func() (string, error) { return path, nil },
	}
}

func TestNativeAnimationPreviewPolicyAndValidation(t *testing.T) {
	for _, tt := range []struct {
		optIn, mode string
	}{
		{optIn: "", mode: "enabled"},
		{optIn: "1", mode: "read-only"},
		{optIn: "1", mode: "off"},
		{optIn: "1", mode: "unknown"},
	} {
		t.Run(tt.optIn+"/"+tt.mode, func(t *testing.T) {
			t.Setenv(previewOptIn, tt.optIn)
			t.Setenv(hidpolicy.Environment, tt.mode)
			k := &Keyboard{}
			if k.CanPreview() {
				t.Fatal("preview reported available")
			}
			if _, err := k.PreviewSpeed(3); err == nil {
				t.Fatal("speed preview not blocked")
			}
			if _, err := k.PreviewColorful(true); err == nil {
				t.Fatal("colorful preview not blocked")
			}
		})
	}
	// The constructor rejects the tier before any policy or device access.
	t.Setenv(previewOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tier := range []keyz.AnimationSpeed{0, 6, 255} {
		if _, err := (&Keyboard{}).PreviewSpeed(tier); err == nil {
			t.Errorf("speed tier %d accepted", tier)
		}
	}
}

func TestReadAnimationReportsEligibilityWithoutWriting(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name     string
		profile  keyz.Profile
		allowed  bool
		speed    keyz.AnimationSpeed
		colorful bool
	}{
		{name: "recognized Neon Stream", profile: animationProfile(11, 0x17), allowed: true, speed: 1, colorful: true},
		{name: "speed zero", profile: animationProfile(11, 0x00)},
		{name: "unrecognized byte", profile: animationProfile(11, 0x51)},
		{name: "other effect", profile: animationProfile(2, 0x17)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &previewSession{profile: tt.profile}
			k := animationKeyboard(s, filepath.Join(t.TempDir(), recoveryBackupName))
			state, err := k.ReadAnimation()
			if err != nil || state.Allowed != tt.allowed || state.Speed != tt.speed || state.Colorful != tt.colorful {
				t.Fatalf("state %+v, error %v", state, err)
			}
			if s.writes != 0 || !s.closed {
				t.Fatalf("read performed %d writes, closed %t", s.writes, s.closed)
			}
		})
	}
}

func TestReadAnimationFollowsHIDPolicy(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "read-only")
	s := &previewSession{profile: animationProfile(11, 0x17)}
	k := animationKeyboard(s, filepath.Join(t.TempDir(), recoveryBackupName))
	state, err := k.ReadAnimation()
	if err != nil || !state.Allowed {
		t.Fatalf("a read must stay possible in read-only mode: %+v, %v", state, err)
	}
	t.Setenv(hidpolicy.Environment, "off")
	// No device opener is installed: the guard must fire first.
	if _, err := (&Keyboard{}).ReadAnimation(); !errors.Is(err, hidpolicy.ErrDisabled) {
		t.Fatalf("HID access not gated: %v", err)
	}
}

func TestAnimationPreviewRefusedBeforeBackupOrWrite(t *testing.T) {
	t.Setenv(previewOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name    string
		profile keyz.Profile
		want    string
	}{
		{name: "other effect", profile: animationProfile(2, 0x17), want: "active Neon Stream"},
		{name: "unrecognized byte", profile: animationProfile(11, 0x51), want: "recognized speed"},
		{name: "speed zero", profile: animationProfile(11, 0x00), want: "recognized speed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &previewSession{profile: tt.profile}
			path := filepath.Join(t.TempDir(), recoveryBackupName)
			k := animationKeyboard(s, path)
			if _, err := k.PreviewSpeed(3); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("speed preview refused with: %v", err)
			}
			if _, err := k.PreviewColorful(true); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("colorful preview refused with: %v", err)
			}
			if s.writes != 0 {
				t.Fatalf("%d writes for a refused preview", s.writes)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("a refused preview must not create a recovery backup")
			}
			if !s.closed {
				t.Fatal("session not released")
			}
		})
	}
}

func TestAnimationPreviewsCancelAndRestore(t *testing.T) {
	t.Setenv(previewOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	for _, tt := range []struct {
		name    string
		preview func(*Keyboard) (PreviewOutcome, error)
		want    byte
	}{
		{name: "speed tier 3", preview: func(k *Keyboard) (PreviewOutcome, error) { return k.PreviewSpeed(3) }, want: 0x37},
		{name: "multicolor off", preview: func(k *Keyboard) (PreviewOutcome, error) { return k.PreviewColorful(false) }, want: 0x10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			initial := animationProfile(11, 0x17)
			s := &previewSession{profile: initial}
			path := filepath.Join(t.TempDir(), recoveryBackupName)
			k := animationKeyboard(s, path)
			s.afterSend = func() {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Fatal("no private backup before the write")
				}
				if s.profile[0x4f] != tt.want {
					t.Fatalf("animation byte 0x%02x, want 0x%02x", s.profile[0x4f], tt.want)
				}
				if _, err := k.PreviewSpeed(5); err == nil {
					t.Fatal("second preview accepted while one is running")
				}
				if !k.CancelPreview() {
					t.Fatal("no preview to cancel")
				}
			}
			outcome, err := tt.preview(k)
			if err != nil || outcome != previewCancelled || s.writes != 2 || s.profile != initial || !s.closed {
				t.Fatalf("outcome %q, error %v, writes %d, closed %t", outcome, err, s.writes, s.closed)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("the backup must be removed after a cancelled preview")
			}
			if k.CancelPreview() {
				t.Fatal("session still reported as running")
			}
		})
	}
}

func TestAnimationPreviewOfflineRefusesEveryAction(t *testing.T) {
	t.Setenv(previewOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	// No opener is installed: any device access would panic instead.
	k := &Keyboard{
		discover: func() ([]string, error) { return nil, nil },
		recovery: func() (string, error) { return filepath.Join(t.TempDir(), recoveryBackupName), nil },
	}
	for _, tt := range []struct {
		name string
		call func() error
	}{
		{name: "speed", call: func() error { _, err := k.PreviewSpeed(3); return err }},
		{name: "colorful", call: func() error { _, err := k.PreviewColorful(true); return err }},
		{name: "read", call: func() error { _, err := k.ReadAnimation(); return err }},
	} {
		if err := tt.call(); err == nil || !strings.Contains(err.Error(), "no wired KEYZ") {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}
