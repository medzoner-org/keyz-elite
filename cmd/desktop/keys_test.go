package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

const (
	capsToF5    = `{"format":"keyz-keys-v1","keys":{"k-caps":{"key":63}},"macros":[]}`
	factoryKeys = `{"format":"keyz-keys-v1","keys":{},"macros":[]}`
)

// keysSession stores the keys and macros it receives.
type keysSession struct {
	previewSession
	last   keyz.Report
	base   keyz.Keymap
	macros keyz.MacroBlock
	writes int
	fail   func(write int) error
}

func (s *keysSession) Send(ctx context.Context, report keyz.Report) error {
	s.last = report
	if report == keyz.KeymapQuery().Report() || report == keyz.MacroQuery().Report() {
		return nil
	}
	if report[1] != 3 && report[1] != 5 {
		return s.previewSession.Send(ctx, report)
	}
	s.writes++
	var err error
	if s.fail != nil {
		err = s.fail(s.writes)
	}
	if err != nil && s.writes != 2 { // The first key write lands, then fails.
		return err
	}
	if report[1] == 5 {
		s.macros = keyz.MacroBlock(report[8:260])
		return err
	}
	s.base = keyz.Keymap(report[8:])
	return err
}

func (s *keysSession) Receive(ctx context.Context) ([]byte, error) {
	switch s.last {
	case keyz.KeymapQuery().Report():
		prefix := s.base.Prefix()
		return append(append([]byte(nil), s.last[:8]...), prefix[:]...), nil
	case keyz.MacroQuery().Report():
		return append(append([]byte(nil), s.last[:8]...), s.macros[:]...), nil
	}
	return s.previewSession.Receive(ctx)
}

func keysFixture(t *testing.T) (*Keyboard, *keysSession, string) {
	t.Helper()
	t.Setenv(replaceOptIn, "1")
	t.Setenv(hidpolicy.Environment, "enabled")
	dir := t.TempDir()
	s := &keysSession{
		previewSession: previewSession{profile: keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}},
		base:           keyz.FactoryKeymap(),
	}
	s.connection = "keys"
	return &Keyboard{
		discover: func() ([]string, error) { return []string{"keyboard"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return s, nil },
		drawings: func() (*os.Root, error) { return os.OpenRoot(dir) },
	}, s, dir
}

func TestApplyKeysSavesConfigurationThenRestoresFactoryKeys(t *testing.T) {
	k, s, dir := keysFixture(t)
	if initial, err := k.KeysConfiguration(); err != nil || initial.Document != "" || len(initial.Choices) == 0 {
		t.Fatalf("initial configuration: %v", err)
	}
	if ok, err := k.ApplyKeys(capsToF5); err != nil || !ok {
		t.Fatal(err)
	}
	if changed := s.base.Prefix().Changed(); len(changed) != 1 || changed[0] != "k-caps" {
		t.Fatalf("changed %v", changed)
	}
	if saved, err := k.KeysConfiguration(); err != nil || saved.Document != capsToF5 {
		t.Fatalf("saved %q, %v", saved.Document, err)
	}
	if info, err := os.Stat(filepath.Join(dir, keysConfigurationName)); err != nil || !private(info) {
		t.Fatalf("private file: %v", err)
	}
	if ok, err := k.ApplyKeys(factoryKeys); err != nil || !ok || s.base != keyz.FactoryKeymap() {
		t.Fatalf("factory keys: %v", err)
	}
}

func TestApplyKeysRefusesBeforeAnyWrite(t *testing.T) {
	for name, tt := range map[string]struct {
		prepare  func(*testing.T, *Keyboard, string)
		document string
		want     error
	}{
		"invalid": {document: "{}", want: errKeysInvalid},
		"policy":  {prepare: func(t *testing.T, _ *Keyboard, _ string) { t.Setenv(replaceOptIn, "") }, document: capsToF5, want: errKeysDisabled},
		"absent":  {prepare: func(_ *testing.T, k *Keyboard, _ string) { k.discover = func() ([]string, error) { return nil, nil } }, document: capsToF5, want: errLightingNoKeyboard},
	} {
		t.Run(name, func(t *testing.T) {
			k, s, dir := keysFixture(t)
			if tt.prepare != nil {
				tt.prepare(t, k, dir)
			}
			if ok, err := k.ApplyKeys(tt.document); ok || err != tt.want || s.writes != 0 {
				t.Fatalf("%t, %v, %d writes", ok, err, s.writes)
			}
		})
	}
}

func TestApplyKeysReportsUnsavedConfigurationAfterVerifiedWrite(t *testing.T) {
	k, s, _ := keysFixture(t)
	k.drawings = func() (*os.Root, error) { return nil, os.ErrPermission }
	if ok, err := k.ApplyKeys(capsToF5); ok || err != errKeysNotSaved || len(s.base.Prefix().Changed()) != 1 {
		t.Fatalf("%t, %v", ok, err)
	}
}

func TestApplyKeysDistinguishesRestoredAndUnrestoredFailures(t *testing.T) {
	lost := errors.New("link lost")
	for name, tt := range map[string]struct {
		fail func(int) error
		want error
	}{
		"restored": {func(write int) error {
			if write == 2 {
				return lost
			}
			return nil
		}, errKeysRolledBack},
		"not restored": {func(write int) error {
			if write >= 2 {
				return lost
			}
			return nil
		}, errKeysNotRestored},
	} {
		t.Run(name, func(t *testing.T) {
			k, s, _ := keysFixture(t)
			s.fail = tt.fail
			if ok, err := k.ApplyKeys(capsToF5); ok || err != tt.want {
				t.Fatalf("%t, %v", ok, err)
			}
			if restored := s.base == keyz.FactoryKeymap(); restored != (tt.want == errKeysRolledBack) {
				t.Fatalf("restored %t", restored)
			}
			if saved, err := k.KeysConfiguration(); err != nil || saved.Document != "" {
				t.Fatalf("unverified configuration saved: %q, %v", saved.Document, err)
			}
		})
	}
}
