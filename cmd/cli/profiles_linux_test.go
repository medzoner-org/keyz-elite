package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/localprofile"
)

func TestProfileHistoryRoundTripWithoutHardware(t *testing.T) {
	stubDiscover(t)
	t.Setenv(hidpolicy.Environment, "off")
	dir := filepath.Join(t.TempDir(), "history")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "profile.json")
	p := localprofile.Profile{Name: "Bureau", Effect: "breathe", Level: 40}
	raw, err := p.Export()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run(t.Context(), []string{"profile", "history", "save", dir, source}, &out); err != nil {
		t.Fatal(err)
	}
	id := string(bytes.TrimSpace(out.Bytes()))
	if id != "0000000001" {
		t.Fatalf("unexpected id: %q", id)
	}
	out.Reset()
	if err := run(t.Context(), []string{"profile", "history", "list", dir}, &out); err != nil {
		t.Fatal(err)
	}
	var list []localRevision
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != id || !bytes.Equal(list[0].Profile, raw) {
		t.Fatalf("unexpected history: %s", &out)
	}
	out.Reset()
	if err := run(t.Context(), []string{"profile", "history", "restore", dir, id}, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(out.Bytes()), raw) {
		t.Fatalf("unexpected restore: %s", &out)
	}
	out.Reset()
	err = run(t.Context(), []string{"profile", "history", "restore", dir, "../secret"}, &out)
	if !errors.Is(err, localprofile.ErrUnknownRevision) || out.Len() != 0 {
		t.Fatalf("non-canonical id: %v, output %s", err, &out)
	}
}

func TestProfileRoundTripWithoutHardware(t *testing.T) {
	stubDiscover(t)
	var exported, imported bytes.Buffer
	if err := run(t.Context(), []string{"profile", "create", "Bureau", "static", "60"}, &exported); err != nil {
		t.Fatal(err)
	}
	p, err := localprofile.Import(exported.Bytes())
	if err != nil || p != (localprofile.Profile{Name: "Bureau", Effect: "static", Level: 60}) {
		t.Fatalf("export : %+v (%v)", p, err)
	}
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(path, exported.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"profile", "import", path}, &imported); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(exported.Bytes(), imported.Bytes()) {
		t.Fatal("profile changed after reimport")
	}
}

func TestProfileImportRejectsNonProfileInputs(t *testing.T) {
	stubDiscover(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.json")
	if err := os.WriteFile(path, []byte(`{"format":"keyz-filaire-profile-v1","profile_hex":"00"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	tooLarge := filepath.Join(dir, "oversize.json")
	if err := os.WriteFile(tooLarge, bytes.Repeat([]byte(" "), localprofile.MaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	public := filepath.Join(dir, "public.json")
	if err := os.WriteFile(public, []byte(`{"format":"keyz-local-profile-v1","version":1,"name":"Bureau","effect":"static","level":60}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(public, 0o666); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, path, link, tooLarge, public, fifo} {
		if err := run(t.Context(), []string{"profile", "import", path}, io.Discard); err == nil {
			t.Errorf("accepted input outside the contract: %s", path)
		}
	}
}

func TestDCTImportWithoutHardware(t *testing.T) {
	stubDiscover(t)
	t.Setenv(hidpolicy.Environment, "off")
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.dct")
	raw := make([]byte, 4+0x34d4)
	copy(raw, []byte{42, 0, 0, 0, 0x45, 0x12, 0xaa, 0xfc, 42})
	raw[4+0x243c], raw[4+0x2fad] = 1, 2
	// A file copied from a Windows disk is often writable by everyone.
	if err := errors.Join(os.WriteFile(path, raw, 0o600), os.Chmod(path, 0o666)); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(t.Context(), []string{"profile", "import-dct", "Bureau", path}, &out); err != nil {
		t.Fatal(err)
	}
	p, err := localprofile.Import(bytes.TrimSpace(out.Bytes()))
	if err != nil || p != (localprofile.Profile{Name: "Bureau", Effect: "breathe", Level: 40}) {
		t.Fatalf("%+v, %v", p, err)
	}
	if kept, err := os.ReadFile(path); err != nil || !bytes.Equal(kept, raw) {
		t.Fatalf("source changed: %v", err)
	}

	link, fifo := filepath.Join(dir, "link"), filepath.Join(dir, "fifo")
	if err := errors.Join(os.Symlink(path, link), unix.Mkfifo(fifo, 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"Bureau", dir}, {"Bureau", link}, {"Bureau", fifo}, {"Bureau", "-"}, {"", path}, {path}} {
		out.Reset()
		if err := run(t.Context(), append([]string{"profile", "import-dct"}, args...), &out); err == nil || out.Len() != 0 {
			t.Errorf("%q: %v, output %q", args, err, &out)
		}
	}
}
