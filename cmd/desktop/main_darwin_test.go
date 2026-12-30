package main

import (
	"errors"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func TestTheAppOnlyReads(t *testing.T) {
	for mode, want := range map[string]error{
		"": hidpolicy.ErrReadOnly, "enabled": hidpolicy.ErrReadOnly, "read-only": hidpolicy.ErrReadOnly,
		"off": hidpolicy.ErrDisabled, "unknown": hidpolicy.ErrDisabled,
	} {
		t.Setenv(hidpolicy.Environment, mode)
		k := newKeyboard()
		if err := hidpolicy.Check(hidpolicy.Write); !errors.Is(err, want) {
			t.Errorf("%q: %v", mode, err)
		}
		if k.CanApplyEffect() || k.AllowReplace() {
			t.Errorf("%q: writes offered", mode)
		}
	}
}
