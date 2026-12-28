package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/evdevremap"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

func TestRemapWriteCommandsStayUnavailable(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "enabled")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	original := discover
	t.Cleanup(func() { discover = original })
	discover = func() ([]string, error) {
		t.Fatal("unavailable remap command reached device discovery")
		return nil, nil
	}
	for _, action := range []string{"preview", "restore", "close"} {
		var out bytes.Buffer
		err := run(t.Context(), []string{"remap-experimental", action, "--confirm"}, &out)
		if err == nil || !strings.Contains(err.Error(), "Usage:") || out.Len() != 0 {
			t.Errorf("%s: expected usage error and no output, got %v / %q", action, err, out.String())
		}
	}
}

func TestRemapPreflightCLI(t *testing.T) {
	const command = "remap-preflight"
	for _, mode := range []string{"off", "read-only"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, mode)
			original := readRemapPreflight
			t.Cleanup(func() { readRemapPreflight = original })
			calls := 0
			readRemapPreflight = func(context.Context) ([2]inputplan.InterfaceID, error) {
				calls++
				return [2]inputplan.InterfaceID{"event1", "event2"}, nil
			}
			var out bytes.Buffer
			if err := run(t.Context(), []string{command, "event3"}, &out); err == nil || calls != 0 || out.Len() != 0 {
				t.Fatal("accepted a caller-selected node")
			}
			err := run(t.Context(), []string{command}, &out)
			if mode == "off" {
				if err == nil || calls != 0 || out.Len() != 0 {
					t.Fatal("disabled policy did not block discovery")
				}
				return
			}
			if err != nil || calls != 1 || out.String() != "{\"status\":\"sysfs-only\",\"candidate_nodes\":[\"event1\",\"event2\"]}\n" {
				t.Fatalf("preflight output=%q calls=%d err=%v", out.String(), calls, err)
			}
		})
	}
}

func TestRemapRecoveryStatusCLI(t *testing.T) {
	const instance evdevjournal.InstanceID = "fixture-instance"
	for _, tc := range []struct {
		name, mode, wantOutput, wantError string
		invalidArgs, journal, corrupt     bool
		state                             remap.RecoveryState
		readErr                           error
		calls                             int
	}{
		{name: "off", mode: "off", journal: true, wantError: "HID access disabled"},
		{name: "extra argument", mode: "read-only", journal: true, invalidArgs: true, wantError: "Usage:"},
		{name: "missing", mode: "read-only", wantOutput: "no-journal"},
		{name: "corrupt", mode: "read-only", corrupt: true, wantError: "unreadable or invalid"},
		{name: "restored", mode: "read-only", journal: true, state: remap.RecoveryAlreadyRestored, calls: 1, wantOutput: "already-restored"},
		{name: "partial", mode: "read-only", journal: true, state: remap.RecoveryRequiresConfirmation, calls: 1, wantOutput: "confirmation-required"},
		{name: "new device", mode: "read-only", journal: true, readErr: evdevremap.ErrInstance, calls: 1, wantError: "does not match"},
		{name: "conflict", mode: "read-only", journal: true, readErr: remap.ErrConflict, calls: 1, wantError: "current keymap"},
		{name: "redacted", mode: "read-only", journal: true, readErr: errors.New("/dev/private"), calls: 1, wantError: "could not be verified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, tc.mode)
			stateHome := t.TempDir()
			t.Setenv("XDG_STATE_HOME", stateHome)
			path := filepath.Join(stateHome, "keyz-elite-400", "evdev-recovery.json")
			if tc.journal || tc.corrupt {
				if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.journal {
				plan, err := inputplan.DemoRemap(false)
				if err != nil {
					t.Fatal(err)
				}
				if err := evdevjournal.Create(path, instance, plan); err != nil {
					t.Fatal(err)
				}
			}
			if tc.corrupt {
				if err := os.WriteFile(path, []byte("invalid"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			original := readRemapRecovery
			t.Cleanup(func() { readRemapRecovery = original })
			readRemapRecovery = func(_ context.Context, entry evdevjournal.Entry) (remap.RecoveryState, error) {
				calls++
				if entry.Instance != instance {
					t.Fatal("wrong journal supplied to inspector")
				}
				return tc.state, tc.readErr
			}
			args := []string{"remap-recovery-status"}
			if tc.invalidArgs {
				args = append(args, "/dev/input/event1")
			}
			var out bytes.Buffer
			err := run(t.Context(), args, &out)
			if calls != tc.calls || strings.Contains(out.String(), string(instance)) {
				t.Fatalf("unexpected inspector calls or instance disclosure: calls=%d", calls)
			}
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || strings.Contains(err.Error(), "/dev/private") || out.Len() != 0 {
					t.Fatalf("unexpected command result: %q, %v", out.String(), err)
				}
				return
			}
			if err != nil || out.String() != `{"status":"`+tc.wantOutput+`"}`+"\n" {
				t.Fatalf("unexpected command result: %q, %v", out.String(), err)
			}
		})
	}
}
