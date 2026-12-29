package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func freeDrive(t *testing.T) string {
	t.Helper()
	for letter := 'Z'; letter > 'D'; letter-- {
		drive := string(letter) + ":"
		if _, err := os.Stat(drive + `\`); os.IsNotExist(err) {
			return drive
		}
	}
	t.Skip("no free drive letter")
	return ""
}

func TestLocalProfilesExportRefusesDriveAlias(t *testing.T) {
	useStateHome(t)
	binding := &LocalProfiles{library: desktopProfileLibrary}
	entry, err := binding.Create("Night", "static", 20)
	if err != nil {
		t.Fatal(err)
	}
	state, err := stateDirectory()
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	for dir, accepted := range map[string]bool{state: false, filepath.Join(state, profileLibraryDir): false, outside: true} {
		drive := freeDrive(t)
		if out, err := exec.Command("subst", drive, dir).CombinedOutput(); err != nil {
			t.Fatalf("subst: %v: %s", err, out)
		}
		binding.savePath = func() (string, error) { return drive + `\export.json`, nil }
		saved, err := binding.Export(entry.ID, entry.Revision)
		if out, err := exec.Command("subst", drive, "/D").CombinedOutput(); err != nil {
			t.Errorf("subst /D: %v: %s", err, out)
		}
		if saved != accepted || !accepted && !errors.Is(err, errInsideState) {
			t.Errorf("export through a drive alias of %s: %t, %v", dir, saved, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "export.json")); err != nil {
		t.Error(err)
	}
}

func TestLocalProfilesExportToAnotherDrive(t *testing.T) {
	useStateHome(t)
	dir, err := os.MkdirTemp(`D:\`, "keyz-test-")
	if err != nil {
		t.Skip("no second writable drive")
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "export.json")
	binding := &LocalProfiles{library: desktopProfileLibrary, savePath: func() (string, error) { return path, nil }}
	entry, err := binding.Create("Night", "static", 20)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := binding.Export(entry.ID, entry.Revision); err != nil || !saved {
		t.Fatalf("export: %t, %v", saved, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestLocalProfilesExportRefusesNetworkAlias(t *testing.T) {
	useStateHome(t)
	binding := &LocalProfiles{library: desktopProfileLibrary}
	entry, err := binding.Create("Night", "static", 20)
	if err != nil {
		t.Fatal(err)
	}
	state, err := stateDirectory()
	if err != nil {
		t.Fatal(err)
	}
	volume := filepath.VolumeName(state)
	share := `\\localhost\` + volume[:1] + "$"
	alias := share + state[len(volume):]
	if _, err := os.Stat(alias); err != nil {
		t.Skipf("no administrative share: %v", err)
	}
	for _, dir := range []string{alias, filepath.Join(alias, profileLibraryDir, string(entry.ID))} {
		binding.savePath = func() (string, error) { return filepath.Join(dir, "export.json"), nil }
		if saved, err := binding.Export(entry.ID, entry.Revision); saved || !errors.Is(err, errInsideState) {
			t.Errorf("export through a network alias: %t, %v", saved, err)
		}
	}
}
