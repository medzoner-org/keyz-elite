package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func TestDiagnoseReportsOnlyBoundedStates(t *testing.T) {
	node := filepath.Join(t.TempDir(), "candidat")
	if err := os.WriteFile(node, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, mode, session string
		candidates          []string
		discoveryError      bool
		want                diagnosticReport
	}{
		{name: "off", mode: "off", session: "invalid-private-value", want: diagnosticReport{"unknown", hidDisabled, false}},
		{name: "invalid configuration", mode: "invalid", session: "tty", want: diagnosticReport{"tty", hidDisabled, false}},
		{name: "read-only", mode: "read-only", session: "wayland", candidates: []string{node}, want: diagnosticReport{"wayland", hidCandidate, false}},
		{name: "absent", mode: "enabled", session: "x11", want: diagnosticReport{"x11", hidAbsent, true}},
		{name: "ambiguous", mode: "enabled", candidates: []string{node, node}, want: diagnosticReport{"unknown", hidAmbiguous, true}},
		{name: "sysfs error", mode: "enabled", discoveryError: true, want: diagnosticReport{"unknown", hidUnavailable, true}},
		{name: "disconnected between checks", mode: "enabled", candidates: []string{filepath.Join(node, "absent")}, want: diagnosticReport{"unknown", hidUnavailable, true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, tt.mode)
			t.Setenv("XDG_SESSION_TYPE", tt.session)
			original := discover
			t.Cleanup(func() { discover = original })
			discover = func() ([]string, error) {
				if tt.want.HID == hidDisabled {
					t.Fatal("discovery must not run")
				}
				if tt.discoveryError {
					return nil, errors.New("private discovery details")
				}
				return tt.candidates, nil
			}
			var out bytes.Buffer
			if err := run(t.Context(), []string{"diagnose"}, &out); err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(tt.want)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(bytes.TrimSpace(out.Bytes()), want) {
				t.Fatalf("diagnostic: %s; want: %s", &out, want)
			}
		})
	}
}
