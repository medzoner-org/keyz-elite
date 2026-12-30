package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"keyz-elite-400/internal/localprofile"
	"keyz-elite-400/internal/statedir"
)

func TestLocalProfilesBridgeRoundTripWithHIDOff(t *testing.T) {
	t.Setenv("KEYZ_HID_MODE", "off")
	useStateHome(t)
	destination := filepath.Join(t.TempDir(), "synthetic-export.json")
	binding := &LocalProfiles{
		library:  desktopProfileLibrary,
		savePath: func() (string, error) { return destination, nil },
	}
	entry, err := binding.Create("Night", "breathe", 20)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 5 || string(fields["revision"]) != `"0000000001"` ||
		string(fields["name"]) != `"Night"` || string(fields["effect"]) != `"breathe"` || string(fields["level"]) != `20` || fields["id"] == nil {
		t.Fatalf("unexpected bridge DTO: %s (%v)", raw, err)
	}
	if saved, err := binding.Export(entry.ID, entry.Revision); err != nil || !saved {
		t.Fatalf("export: %t, %v", saved, err)
	}
	document, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(destination)
	if err != nil || !private(info) {
		t.Fatalf("export is not private: %v, %v", info, err)
	}
	expected, err := (localprofile.Profile{Name: "Night", Effect: "breathe", Level: 20}).Export()
	if err != nil || string(document) != string(expected) {
		t.Fatalf("unexpected v1 JSON: %s, %v", document, err)
	}
	binding.openPath = func() (string, error) { return destination, nil }
	imported, err := binding.Import()
	if err != nil || imported == nil || imported.ID == entry.ID || imported.LocalRevision != entry.LocalRevision {
		t.Fatalf("import: %+v, %v", imported, err)
	}
	if saved, err := binding.Export(entry.ID, entry.Revision); err == nil || saved {
		t.Fatalf("export overwrote an existing document: %t, %v", saved, err)
	}
	after, err := os.ReadFile(destination)
	if err != nil || string(after) != string(document) {
		t.Fatalf("original destination changed: %s, %v", after, err)
	}
	target := filepath.Join(t.TempDir(), "not-created.json")
	link := filepath.Join(filepath.Dir(destination), "existing-link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	binding.savePath = func() (string, error) { return link, nil }
	if saved, err := binding.Export(entry.ID, entry.Revision); err == nil || saved {
		t.Fatalf("export followed a symbolic link: %t, %v", saved, err)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symbolic link target was changed: %v", err)
	}
	binding.savePath = func() (string, error) { return "", nil }
	if saved, err := binding.Export(entry.ID, entry.Revision); err != nil || saved {
		t.Fatalf("cancelled export: %t, %v", saved, err)
	}
	entries, err := (&LocalProfiles{library: desktopProfileLibrary}).List()
	if err != nil || len(entries) != 2 {
		t.Fatalf("reopened library: %+v, %v", entries, err)
	}
}

func TestLocalProfilesBridgeRejectsInvalidInput(t *testing.T) {
	t.Setenv("KEYZ_HID_MODE", "off")
	useStateHome(t)
	binding := &LocalProfiles{library: desktopProfileLibrary}
	document := filepath.Join(t.TempDir(), "import.json")
	binding.openPath = func() (string, error) { return document, nil }
	for _, invalid := range []string{
		"",
		"\xff",
		`{"format":"keyz-filaire-profile-v1","profile_hex":"00"}`,
		`{"format":"keyz-local-profile-v1","version":2,"name":"Night","effect":"static","level":20}`,
		`{"format":"keyz-local-profile-v1","version":1,"name":"Night","effect":"static","level":20,"path":"/tmp/synthetic"}`,
		strings.Repeat(" ", localprofile.MaxBytes+1),
	} {
		if err := os.WriteFile(document, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if entry, err := binding.Import(); err == nil || entry != nil {
			t.Fatal("invalid import accepted")
		}
	}
	for _, unreadable := range []string{filepath.Dir(document), document + ".missing"} {
		binding.openPath = func() (string, error) { return unreadable, nil }
		if _, err := binding.Import(); err == nil || strings.Contains(err.Error(), unreadable) {
			t.Fatalf("unreadable import: %v", err)
		}
	}
	binding.openPath = func() (string, error) { return "", nil }
	if entry, err := binding.Import(); err != nil || entry != nil {
		t.Fatalf("cancelled import: %+v, %v", entry, err)
	}
	for _, level := range []int{-256, 21, 256, 276} {
		if _, err := binding.Create("Night", "static", level); err == nil {
			t.Fatalf("invalid brightness %d accepted", level)
		}
	}
	if _, err := binding.Create("Bad\nName", "static", 0); err == nil {
		t.Fatal("invalid name accepted")
	}
	if _, err := binding.Create("Night", "invalid-effect", 0); err == nil {
		t.Fatal("invalid effect accepted")
	}
	if err := binding.Delete("../elsewhere", "0000000001"); !errors.Is(err, localprofile.ErrUnknownProfile) {
		t.Fatalf("invalid ID: %v", err)
	}
	entries, err := binding.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("rejected input changed the library: %+v, %v", entries, err)
	}
}

func TestLocalProfilesExportRefusesStateDirectoryAndSymlinkAlias(t *testing.T) {
	t.Setenv("KEYZ_HID_MODE", "off")
	home := filepath.Join(t.TempDir(), "missing", "state")
	setStateHome(t, home)
	state, err := statedir.Path()
	if err != nil {
		t.Fatal(err)
	}
	binding := &LocalProfiles{library: desktopProfileLibrary}
	entry, err := binding.Create("Night", "static", 20)
	if err != nil {
		t.Fatal(err)
	}
	internal := filepath.Join(state, profileLibraryDir)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(internal, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{internal, alias, filepath.Join(alias, string(entry.ID)), state} {
		binding.savePath = func() (string, error) { return filepath.Join(path, "export.json"), nil }
		if ok, err := binding.Export(entry.ID, entry.Revision); ok || !errors.Is(err, errInsideState) {
			t.Fatalf("export into application state accepted: %t, %v", ok, err)
		}
	}
	if entries, err := binding.List(); err != nil || len(entries) != 1 {
		t.Fatalf("library no longer readable: %+v, %v", entries, err)
	}
}

func TestContainsDirectoryIsBounded(t *testing.T) {
	tree, outside := t.TempDir(), t.TempDir()
	nested := filepath.Join(tree, "a", "b")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]bool{tree: true, nested: true, outside: false} {
		if got, err := containsDirectory(tree, dir); err != nil || got != want {
			t.Errorf("containsDirectory(%s) = %t, %v", dir, got, err)
		}
	}
	for i := range maxStateEntries {
		if err := os.WriteFile(filepath.Join(nested, strconv.Itoa(i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := containsDirectory(tree, outside); err == nil {
		t.Error("accepted a state directory which is too large to check")
	}
}

func TestLocalProfilesOneDialogAtATime(t *testing.T) {
	useStateHome(t)
	binding := &LocalProfiles{library: desktopProfileLibrary}
	entry, err := binding.Create("Night", "static", 20)
	if err != nil {
		t.Fatal(err)
	}
	binding.openPath = func() (string, error) {
		if _, err := binding.Export(entry.ID, entry.Revision); !errors.Is(err, localprofile.ErrBusy) {
			t.Errorf("export during an import: %v", err)
		}
		if _, err := binding.Import(); !errors.Is(err, localprofile.ErrBusy) {
			t.Errorf("import during an import: %v", err)
		}
		return "", nil
	}
	if _, err := binding.Import(); err != nil {
		t.Fatal(err)
	}
}
