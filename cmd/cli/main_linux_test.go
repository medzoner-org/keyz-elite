package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
)

// fakeKEYZ answers only the expected protocol requests: any arbitrary HID
// request makes Receive fail.
type fakeKEYZ struct {
	request keyz.Report
	profile keyz.Profile
	writes  int
}

func (d *fakeKEYZ) Send(_ context.Context, report keyz.Report) error {
	d.request = report
	if report[1] == 0x04 {
		d.writes++
		copy(d.profile[:], report[8:136])
	}
	return nil
}

func (d *fakeKEYZ) Receive(_ context.Context) ([]byte, error) {
	if d.request == keyz.IdentityQuery() {
		return []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"), nil
	}
	if d.request != keyz.ProfileQuery() {
		return nil, errors.New("unexpected HID request")
	}
	return append(append([]byte(nil), d.request[:8]...), d.profile[:]...), nil
}

func baselineProfile() keyz.Profile {
	return keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
}

func saveFixture(t *testing.T, profile keyz.Profile) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := engine.SaveBackup(path, profile); err != nil {
		t.Fatal(err)
	}
	return path
}

// stubDiscover fails the test if any command reaches the device layer.
func stubDiscover(t *testing.T) {
	t.Helper()
	original := discover
	discover = func() ([]string, error) {
		t.Error("device discovery must not run for this command")
		return nil, nil
	}
	t.Cleanup(func() { discover = original })
}

func TestStatusAndRestore(t *testing.T) {
	baseline := baselineProfile()
	device := &fakeKEYZ{profile: baseline}
	var out bytes.Buffer
	if _, err := validateArgs([]string{"restore"}); err == nil {
		t.Fatal("backup path required")
	}
	command, err := validateArgs([]string{"status"})
	if err != nil {
		t.Fatal(err)
	}
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "{\"effect\":11,\"name\":\"neon-stream\",\"brightness\":100}\n" {
		t.Fatalf("status: %s", got)
	}
	path := saveFixture(t, baseline)
	device.profile[78] = 12
	out.Reset()
	command, err = validateArgs([]string{"restore", path})
	if err != nil {
		t.Fatal(err)
	}
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	if device.writes != 1 || device.profile != baseline || out.String() != "Backup profile present and verified.\n" {
		t.Fatalf("restoration not confirmed: %d writes, output %q", device.writes, out.String())
	}
}

func TestAnimationReadsWithoutWritingSettings(t *testing.T) {
	command, err := validateArgs([]string{"animation"})
	if err != nil {
		t.Fatal(err)
	}
	baseline := baselineProfile()
	baseline[79] = 0x17
	device := &fakeKEYZ{profile: baseline}
	var out bytes.Buffer
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	var got keyz.AnimationObservation
	want := keyz.AnimationObservation{Raw: 0x17, Speed: 1, Colorful: true, Recognized: true}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got != want {
		t.Fatalf("animation status %s: %v", out.String(), err)
	}
	if device.writes != 0 || device.profile != baseline {
		t.Fatal("reading animation modified settings")
	}
}

func TestAnimationPreviewArguments(t *testing.T) {
	for _, args := range [][]string{{"preview-speed", "0", "b.json"}, {"preview-speed", "261", "b.json"},
		{"preview-colorful", "false", "b.json"}, {"preview-colorful", "off", "-"}} {
		if _, err := validateArgs(args); err == nil {
			t.Errorf("accepted invalid arguments: %v", args)
		}
	}
	for _, args := range [][]string{{"preview-speed", "5", "b.json"}, {"preview-colorful", "off", "b.json"}} {
		command, err := validateArgs(args)
		if err != nil || !command.change.PreviewOnly() || budgetFor(args) != previewBudget {
			t.Errorf("invalid preview command %v: %v", args, err)
		}
	}
}

func TestEffectsJSONWithoutDevice(t *testing.T) {
	stubDiscover(t)
	var out bytes.Buffer
	if err := run(t.Context(), []string{"effects"}, &out); err != nil {
		t.Fatal(err)
	}
	var effects []json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &effects); err != nil {
		t.Fatalf("effects is not a JSON list: %v (%s)", err, out.String())
	}
	if len(effects) != 15 {
		t.Fatalf("got %d effects, want 15: %s", len(effects), out.String())
	}
	for i, effect := range effects {
		if len(effect) == 0 {
			t.Fatalf("effect %d is empty", i)
		}
	}
	if !strings.Contains(out.String(), "static") || !strings.Contains(out.String(), "blossoming") {
		t.Fatalf("effect names missing: %s", out.String())
	}
}

func TestInvalidInputRejectedBeforeDevice(t *testing.T) {
	stubDiscover(t)
	path := filepath.Join(t.TempDir(), "backup.json")
	for _, args := range [][]string{
		{"brightness", "-1", path},
		{"brightness", "101", path},
		{"brightness", "abc", path},
		{"brightness", "80.5", path},
		{"brightness", "50", path},
		{"brightness", "80", ""},
		{"brightness", "80", "-"},
		{"brightness", "80"},
		{"brightness", "80", path, "extra"},
		{"effect", "unknown-effect", path},
		{"sleep", "0", path},
		{"sleep", "45", path},
		{"sleep", "150", path},
		{"sleep", "1230", path},
		{"sleep", "-30", path},
		{"sleep", "never"},
		{"debounce", "0", path},
		{"debounce", "6", path},
		{"debounce", "x", path},
		{"power", "extra"},
		{"preview", "unknown-effect", path},
		{"effect", "static"},
		{"preview", "static", "-"},
		{"restore"},
		{"backup", "-"},
		{"effects", "extra"},
		{"nawak"},
	} {
		if _, err := validateArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
		if err := run(t.Context(), args, io.Discard); err == nil {
			t.Errorf("%v accepted by run", args)
		}
	}
}

func TestBrightnessBoundsAccepted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.json")
	for _, level := range []string{"0", "100"} {
		command, err := validateArgs([]string{"brightness", level, path})
		if err != nil {
			t.Fatalf("%s %% rejected: %v", level, err)
		}
		if command.cmd != "brightness" || command.path != path {
			t.Fatalf("spec for %s %%: %+v", level, command)
		}
	}
}

func TestMissingBackupRejectedBeforeDevice(t *testing.T) {
	stubDiscover(t)
	args := []string{"brightness", "80", filepath.Join(t.TempDir(), "absent.json")}
	if _, err := validateArgs(args); err != nil {
		t.Fatalf("syntax must be valid: %v", err)
	}
	err := run(t.Context(), args, io.Discard)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want missing backup", err)
	}
}

func TestRejectsWorldReadableBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	command, err := validateArgs([]string{"restore", path})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPaths(command); err == nil {
		t.Fatal("world readable backup accepted")
	}
}

func TestBrightnessWritesOnlyExpectedProfile(t *testing.T) {
	baseline := baselineProfile()
	path := saveFixture(t, baseline)
	command, err := validateArgs([]string{"brightness", "80", path})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPaths(command); err != nil {
		t.Fatal(err)
	}
	device := &fakeKEYZ{profile: baseline}
	var out bytes.Buffer
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	if device.writes != 1 || device.profile[78] != 16 {
		t.Fatalf("%d writes, raw brightness %d, want one write of 16", device.writes, device.profile[78])
	}
	if out.String() != "Setting applied and kept.\n" {
		t.Fatalf("output: %q", out.String())
	}
}

func TestEffectWritesOnlyExpectedProfile(t *testing.T) {
	baseline := baselineProfile()
	path := saveFixture(t, baseline)
	command, err := validateArgs([]string{"effect", "static", path})
	if err != nil {
		t.Fatal(err)
	}
	device := &fakeKEYZ{profile: baseline}
	var out bytes.Buffer
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	if device.writes != 1 || device.profile[10] != 1 {
		t.Fatalf("%d writes, effect %d, want one write of static", device.writes, device.profile[10])
	}
}

func TestPreviewRestoresAfterFiveSeconds(t *testing.T) {
	if testing.Short() {
		t.Skip("preview waits five seconds")
	}
	baseline := baselineProfile()
	path := saveFixture(t, baseline)
	command, err := validateArgs([]string{"preview", "static", path})
	if err != nil {
		t.Fatal(err)
	}
	device := &fakeKEYZ{profile: baseline}
	var out bytes.Buffer
	start := time.Now()
	if err := operate(t.Context(), device, command, &out); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 5*time.Second {
		t.Fatalf("preview returned after %v, want the five second preview", elapsed)
	}
	if device.writes != 2 || device.profile != baseline {
		t.Fatalf("%d writes, profile restored: %v", device.writes, device.profile == baseline)
	}
	if out.String() != "Preview finished; setting restored.\n" {
		t.Fatalf("output: %q", out.String())
	}
}

func TestBudgetFor(t *testing.T) {
	if got := budgetFor([]string{"preview", "static", "backup.json"}); got != previewBudget {
		t.Fatalf("preview budget: %v", got)
	}
	for _, args := range [][]string{nil, {"status"}, {"brightness", "80", "backup.json"}, {"restore", "backup.json"}} {
		if got := budgetFor(args); got != ioBudget {
			t.Fatalf("budget for %v: %v, want %v", args, got, ioBudget)
		}
	}
	if previewBudget <= 5*time.Second {
		t.Fatalf("preview budget must cover the five second preview: %v", previewBudget)
	}
}
