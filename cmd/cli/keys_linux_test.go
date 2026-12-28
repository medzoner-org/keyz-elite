package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/keyz"
)

func TestKeysRequireConsentAndValidFileBeforeDiscovery(t *testing.T) {
	stubDiscover(t)
	invalid := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(invalid, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"keys"}, {"keys", "reset"}, {"keys", "apply", "keys.json"}, {"keys", "apply", acceptKeyLoss},
		{"keys", "apply", acceptKeyLoss, invalid}, {"keys", "apply", acceptKeyLoss, "missing.json"},
		{"keys", "status", "extra"},
	} {
		if err := run(t.Context(), args, io.Discard); err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
}

type factoryKEYZ struct{ fakeKEYZ }

func (d *factoryKEYZ) Receive(ctx context.Context) ([]byte, error) {
	if d.request != keyz.KeymapQuery().Report() && d.request != keyz.MacroQuery().Report() {
		return d.fakeKEYZ.Receive(ctx)
	}
	block := keyz.MacroBlock{}
	if d.request == keyz.KeymapQuery().Report() {
		block = keyz.MacroBlock(keyz.FactoryKeymap().Prefix())
	}
	return append(append([]byte(nil), d.request[:8]...), block[:]...), nil
}

func TestKeysStatusReportsFactoryState(t *testing.T) {
	var out bytes.Buffer
	if err := keysStatus(t.Context(), &factoryKEYZ{}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "{\"readable_slots\":63,\"changed_keys\":[],\"macros_stored\":false}\n" {
		t.Fatal(got)
	}
}
