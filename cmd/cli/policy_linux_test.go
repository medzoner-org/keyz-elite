package main

import (
	"errors"
	"io"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func TestHardwareModesGateBeforeDiscovery(t *testing.T) {
	stubDiscover(t)
	for _, mode := range []string{"off", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, mode)
			for _, cmd := range [][]string{
				{"discover"}, {"identify"}, {"status"}, {"animation"}, {"backup", "new.json"}, {"restore", "old.json"},
				{"brightness", "60", "old.json"}, {"effect", "static", "old.json"},
				{"preview", "breathe", "old.json"},
				{"preview-speed", "5", "old.json"}, {"preview-colorful", "off", "old.json"},
				{"keys", "status"}, {"keys", "reset", acceptKeyLoss},
			} {
				if err := run(t.Context(), cmd, io.Discard); !errors.Is(err, hidpolicy.ErrDisabled) {
					t.Fatalf("%v : %v", cmd, err)
				}
			}
			for _, cmd := range [][]string{{"effects"}, {"profile", "create", "Bureau", "static", "60"}} {
				if err := run(t.Context(), cmd, io.Discard); err != nil {
					t.Fatalf("offline command %v: %v", cmd, err)
				}
			}
		})
	}
	t.Run("read-only", func(t *testing.T) {
		t.Setenv(hidpolicy.Environment, "read-only")
		for _, cmd := range [][]string{
			{"restore", "old.json"}, {"brightness", "60", "old.json"},
			{"effect", "static", "old.json"}, {"preview", "breathe", "old.json"},
			{"preview-speed", "5", "old.json"}, {"preview-colorful", "off", "old.json"},
			{"keys", "reset", acceptKeyLoss}, {"keys", "apply", acceptKeyLoss, "../../docs/examples/keys-trial.json"},
		} {
			if err := run(t.Context(), cmd, io.Discard); !errors.Is(err, hidpolicy.ErrReadOnly) {
				t.Fatalf("%v : %v", cmd, err)
			}
		}
		if err := hidpolicy.Check(hidpolicy.Read); err != nil {
			t.Fatal(err)
		}
	})
}
