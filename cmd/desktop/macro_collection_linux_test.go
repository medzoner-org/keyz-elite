package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/macrolibrary"
)

func TestDesktopMacroCollection(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("KEYZ_HID_MODE", "off")
	p := &InputPlanner{}
	path := filepath.Join(state, "keyz-elite-400", macroCollectionDir, "collection.json")
	initial, err := p.LoadMacroCollection()
	if err != nil || initial.Revision != "" || initial.Documents == nil || len(initial.Documents) != 0 {
		t.Fatalf("load missing collection: %+v, %v", initial, err)
	}
	for _, tc := range []struct {
		revision string
		docs     []string
	}{{"invalid", []string{}}, {"", nil}, {"", []string{"{}"}}, {"", make([]string, macrolibrary.MaxMacros+1)}} {
		if _, err := p.SaveMacroCollection(tc.revision, tc.docs); err == nil {
			t.Fatal("accepted malformed bridge request")
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid request created a snapshot: %v", err)
	}
	const doc = `{"format":"keyz-macro-v1","id":"demo","name":"Demo","cycles":1,"events":[{"code":63,"action":1,"delay_ms":0},{"code":63,"action":0,"delay_ms":10}]}`
	revision, err := p.SaveMacroCollection(initial.Revision, []string{doc})
	if err != nil || len(revision) != 64 {
		t.Fatalf("save: %v", err)
	}
	other := &InputPlanner{}
	if _, err := other.SaveMacroCollection("", []string{}); !errors.Is(err, macrolibrary.ErrStale) {
		t.Fatalf("save without first loading existing collection: %v", err)
	}
	loaded, err := other.LoadMacroCollection()
	if err != nil || loaded.Revision != revision || len(loaded.Documents) != 1 || loaded.Documents[0] != doc+"\n" {
		t.Fatalf("round trip: %+v, %v", loaded, err)
	}
	if _, err := other.SaveMacroCollection(loaded.Revision, []string{}); err != nil {
		t.Fatalf("explicitly clear persisted collection: %v", err)
	}
}

func TestDesktopMacroStoreStaysInsideOpenedStateDirectory(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	root, err := desktopMacroRoot()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	path := filepath.Join(state, "keyz-elite-400")
	original := filepath.Join(state, "original")
	if err := os.Rename(path, original); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, macroCollectionDir), 0o700); err != nil {
		t.Fatal(err)
	}
	store := macrolibrary.NewStoreAt(root, macroCollectionDir)
	if _, err := store.Save(macrolibrary.Revision{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(original, macroCollectionDir, "collection.json")); err != nil {
		t.Fatalf("snapshot missing from opened directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(path, macroCollectionDir, "collection.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory was used: %v", err)
	}
}
