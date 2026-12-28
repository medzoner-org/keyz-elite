package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
)

func TestAboutDetailsOfAStandardSetup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv(hidpolicy.Environment, "off")
	got := new(About).Details()
	if got.State != "~/.local/state/keyz-elite-400" || got.Config != "~/.config/keyz-elite-400" {
		t.Fatalf("%+v", got)
	}
	if got.HIDMode != "off" || got.Kernel == "" || got.Build.Version == "" {
		t.Fatalf("%+v", got)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("created %v, %v", entries, err)
	}
}

func TestAboutDetailsNeverIdentifyTheUser(t *testing.T) {
	const secret = "jane-doe"
	home := filepath.Join(t.TempDir(), secret)
	for _, base := range []string{home, "/srv/" + secret} {
		t.Setenv("HOME", home)
		for _, name := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME"} {
			t.Setenv(name, filepath.Join(base, secret))
		}
		for _, name := range []string{"XDG_CURRENT_DESKTOP", "XDG_SESSION_TYPE", hidpolicy.Environment} {
			t.Setenv(name, secret)
		}
		raw, err := json.Marshal(new(About).Details())
		if err != nil || strings.Contains(string(raw), secret) {
			t.Fatalf("%s, %v", raw, err)
		}
	}
}

func TestBindingsAreAcceptedByWails(t *testing.T) {
	for _, binding := range bindings(newKeyboard(), &LocalProfiles{}, newGames()) {
		kind := reflect.TypeOf(binding)
		if kind.Kind() != reflect.Pointer || kind.Elem().Kind() != reflect.Struct {
			t.Errorf("%v is not a pointer to a struct", kind)
		}
	}
}

func TestSystemName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	for content, want := range map[string]string{
		"NAME=x\nPRETTY_NAME=\"Ubuntu 26.04 LTS\"\n": "Ubuntu 26.04 LTS",
		"PRETTY_NAME=Arch\n":                         "Arch",
		"NAME=x\n":                                   "",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := systemName(path); got != want {
			t.Errorf("%q: %q", content, got)
		}
	}
	if systemName(path+"x") != "" {
		t.Error("missing file")
	}
}
