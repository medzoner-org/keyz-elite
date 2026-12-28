package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

// Sleep and debounce as read on hardware.
func powerProfile() keyz.Profile {
	profile := baselineProfile()
	profile[0x18] = 12
	return profile
}

func operatePower(t *testing.T, device engine.Transport, args ...string) (string, error) {
	t.Helper()
	command, err := validateArgs(args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = operate(t.Context(), device, command, &out)
	return out.String(), err
}

func TestPowerSettingsReadWriteAndRestore(t *testing.T) {
	baseline := powerProfile()
	device := &fakeKEYZ{profile: baseline}
	out, err := operatePower(t, device, "power")
	if err != nil || out != `{"sleep_raw":12,"sleep_seconds_inferred":360,"debounce_level":1}`+"\n" || device.writes != 0 {
		t.Fatalf("%q, %v, %d writes", out, err, device.writes)
	}
	for _, tt := range []struct {
		command, value string
		offset         int
		raw            byte
	}{{"sleep", "30", 0x18, 1}, {"sleep", "never", 0x18, 0}, {"debounce", "4", 0x03, 3}} {
		t.Run(tt.command+" "+tt.value, func(t *testing.T) {
			device := &fakeKEYZ{profile: baseline}
			path := saveFixture(t, baseline)
			want := baseline
			want[tt.offset] = tt.raw
			if _, err := operatePower(t, device, tt.command, tt.value, path); err != nil || device.profile != want || device.writes != 1 {
				t.Fatalf("write: %v, %d writes", err, device.writes)
			}
			if _, err := operatePower(t, device, "restore", path); err != nil || device.profile != baseline || device.writes != 2 {
				t.Fatalf("restore: %v, %d writes", err, device.writes)
			}
		})
	}
}

// unstableKEYZ changes an unrelated byte at each profile read.
type unstableKEYZ struct{ fakeKEYZ }

func (d *unstableKEYZ) Receive(ctx context.Context) ([]byte, error) {
	d.profile[0x20]++
	return d.fakeKEYZ.Receive(ctx)
}

func TestPowerSettingsRefuseUnsafeWrites(t *testing.T) {
	baseline := powerProfile()
	path := saveFixture(t, baseline)
	for _, args := range [][]string{{"sleep", "30", path}, {"debounce", "4", path}} {
		stale := &fakeKEYZ{profile: baseline}
		stale.profile[78] = 12
		if _, err := operatePower(t, stale, args...); !errors.Is(err, engine.ErrChanged) || stale.writes != 0 {
			t.Fatalf("stale backup: %v, %d writes", err, stale.writes)
		}
		unstable := &unstableKEYZ{fakeKEYZ{profile: baseline}}
		if _, err := operatePower(t, unstable, args...); !errors.Is(err, engine.ErrUnstable) || unstable.writes != 0 {
			t.Fatalf("unstable profile: %v, %d writes", err, unstable.writes)
		}
	}

	unlisted := baseline
	unlisted[0x18] = 5 // Readable, but restore would refuse it.
	device := &fakeKEYZ{profile: unlisted}
	if _, err := operatePower(t, device, "sleep", "30", saveFixture(t, unlisted)); err == nil || device.writes != 0 {
		t.Fatalf("unrestorable value: %v, %d writes", err, device.writes)
	}

	stubDiscover(t)
	missing := filepath.Join(t.TempDir(), "missing.json")
	for _, command := range [][]string{{"sleep", "30"}, {"debounce", "4"}} {
		t.Setenv(hidpolicy.Environment, "read-only")
		if err := run(t.Context(), append(command, path), &bytes.Buffer{}); err == nil {
			t.Fatal("write allowed in read-only mode")
		}
		t.Setenv(hidpolicy.Environment, "enabled")
		if err := run(t.Context(), append(command, missing), &bytes.Buffer{}); err == nil {
			t.Fatal("write allowed without a backup")
		}
	}
}

// The keyboard changes byte 0x36 by itself, as seen after a wireless trial.
func TestRestoreKeepsTheFlagManagedByTheKeyboard(t *testing.T) {
	baseline := powerProfile()
	baseline[0x36] = 1
	path := saveFixture(t, baseline)
	device := &fakeKEYZ{profile: baseline}
	device.profile[0x36], device.profile[0x18] = 0, 1
	want := baseline
	want[0x36] = 0
	if _, err := operatePower(t, device, "restore", path); err != nil || device.profile != want || device.writes != 1 {
		t.Fatalf("restore: %v, %d writes", err, device.writes)
	}
	if _, err := operatePower(t, device, "restore", path); err != nil || device.writes != 1 {
		t.Fatalf("nothing left to restore: %v, %d writes", err, device.writes)
	}
	device.profile[0x36] = 2
	if _, err := operatePower(t, device, "restore", path); err == nil || device.writes != 1 {
		t.Fatalf("unknown flag value: %v, %d writes", err, device.writes)
	}
}
