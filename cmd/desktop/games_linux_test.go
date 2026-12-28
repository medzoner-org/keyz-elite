package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/statedir"
	"keyz-elite-400/internal/steamlib"
)

const gamesDocument = `{"format":"keyz-games-v1","games":{"70":"breathe","730":40}}`

type fakeSystemd struct {
	state string
	calls []string
	stuck bool // Commands succeed without effect.
	err   error
}

func (s *fakeSystemd) run(args ...string) (string, error) {
	if args[0] == "show" {
		return s.state, nil
	}
	s.calls = append(s.calls, strings.Join(args, " "))
	if !s.stuck {
		s.state = map[string]string{"enable": unitRunning, "disable": unitOff}[args[0]]
	}
	return "", s.err
}

func testGames(t *testing.T, state string) (*Games, *fakeSystemd, string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "keyz")
	systemd := &fakeSystemd{state: state}
	return &Games{
		configDir: func() (string, error) { return dir, nil },
		installed: func() []steamlib.Game { return []steamlib.Game{{ID: 70, Name: "Half-Life"}} },
		systemctl: systemd.run,
	}, systemd, filepath.Join(dir, gamesFileName)
}

const (
	unitRunning = "LoadState=loaded\nActiveState=active\nUnitFileState=enabled\n"
	unitOff     = "LoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n"
)

func TestGamesAreSavedWithoutTouchingTheService(t *testing.T) {
	games, systemd, path := testGames(t, unitRunning)
	empty, err := games.LoadGames()
	if err != nil || empty.Revision != "" || !empty.Service.Active || len(empty.Installed) != 1 {
		t.Fatalf("%+v, %v", empty, err)
	}
	saved, err := games.SaveGames("", gamesDocument)
	if err != nil || saved.Revision == "" || !strings.Contains(saved.Document, `"730": 40`) {
		t.Fatalf("%+v, %v", saved, err)
	}
	if len(systemd.calls) != 0 {
		t.Fatal(systemd.calls)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v, %v", info, err)
	}
	// Another program changed the file since it was loaded.
	if _, err := games.SaveGames("", gamesDocument); err == nil {
		t.Fatal("stale revision accepted")
	}
	if _, err := games.SaveGames(saved.Revision, `{"format":"keyz-games-v1","games":{"70":"disco"}}`); err == nil {
		t.Fatal("unknown effect accepted")
	}
	if _, err := games.SaveGames(saved.Revision, `{"format":"keyz-games-v1","games":{}}`); err != nil {
		t.Fatal(err)
	}
}

func TestDamagedGamesFileIsNeverReplaced(t *testing.T) {
	games, _, path := testGames(t, unitOff)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := games.LoadGames(); err != nil || got.Error == "" || !got.Service.Installed {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := games.SetGamesService(false); err != nil {
		t.Fatal(err) // Can always be stopped.
	}
	if _, err := games.SaveGames("", gamesDocument); err == nil {
		t.Fatal("damaged file replaced")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "mine" {
		t.Fatalf("%q, %v", raw, err)
	}
}

func TestGamesServiceSwitch(t *testing.T) {
	games, systemd, _ := testGames(t, unitOff)
	if _, err := games.SetGamesService(true); err == nil || len(systemd.calls) != 0 {
		t.Fatalf("enabled without games: %v", systemd.calls)
	}
	if _, err := games.SaveGames("", gamesDocument); err != nil || len(systemd.calls) != 0 {
		t.Fatalf("%v, %v", systemd.calls, err)
	}
	if _, err := games.SetGamesService(true); err != nil {
		t.Fatal(err)
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	if _, err := games.SetGamesService(true); !errors.Is(err, hidpolicy.ErrReadOnly) {
		t.Fatal(err)
	}
	if _, err := games.SetGamesService(false); err != nil {
		t.Fatal(err) // Stopping is always allowed.
	}
	want := []string{"enable --now " + gamesService, "disable --now " + gamesService}
	if !slices.Equal(systemd.calls, want) {
		t.Fatal(systemd.calls)
	}
	systemd.err = errors.New("failed")
	if _, err := games.SetGamesService(false); err == nil {
		t.Fatal("failure hidden")
	}
}

func TestGamesServiceWhichDoesNotObeyIsReported(t *testing.T) {
	games, systemd, _ := testGames(t, unitOff)
	systemd.stuck = true
	if _, err := games.SaveGames("", gamesDocument); err != nil {
		t.Fatal(err)
	}
	if _, err := games.SetGamesService(true); err == nil {
		t.Fatal("failed start hidden")
	}
	systemd.state = unitRunning
	if _, err := games.SetGamesService(false); err == nil {
		t.Fatal("failed stop hidden")
	}
	systemd.state = "LoadState=loaded\nActiveState=active\nUnitFileState=disabled\n"
	if _, err := games.SetGamesService(true); err == nil {
		t.Fatal("service which will not start at login hidden")
	}
	games.systemctl = func(args ...string) (string, error) {
		if args[0] == "show" {
			return "", errors.New("timeout")
		}
		return "", nil
	}
	if _, err := games.SetGamesService(false); err == nil {
		t.Fatal("unknown state reported as off")
	}
}

func TestGamesFileLinkIsKept(t *testing.T) {
	games, _, path := testGames(t, unitOff)
	target := filepath.Join(t.TempDir(), "dotfiles.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := games.SaveGames("", gamesDocument); err == nil {
		t.Fatal("dangling link replaced")
	}
	if err := os.WriteFile(target, []byte(`{"format":"keyz-games-v1","games":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := games.LoadGames()
	if err != nil || loaded.Error != "" {
		t.Fatalf("%+v, %v", loaded, err)
	}
	if _, err := games.SaveGames(loaded.Revision, gamesDocument); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(target)
	if link, linkErr := os.Readlink(path); err != nil || linkErr != nil || link != target || !strings.Contains(string(raw), "breathe") {
		t.Fatalf("%s, %v, %v", raw, err, linkErr)
	}
}

func TestGamesReportServiceStateAndPendingRecovery(t *testing.T) {
	for state, want := range map[string]GamesService{
		"LoadState=not-found\nActiveState=inactive\nUnitFileState=\n": {},
		unitOff:     {Installed: true},
		unitRunning: {Installed: true, Enabled: true, Active: true},
		"LoadState=loaded\nActiveState=failed\nUnitFileState=enabled\n":  {Installed: true, Enabled: true},
		"LoadState=loaded\nActiveState=active\nUnitFileState=disabled\n": {Installed: true, Active: true},
	} {
		games, _, _ := testGames(t, state)
		if got, err := games.LoadGames(); err != nil || got.Service != want || got.Blocked {
			t.Errorf("%q: %+v, %v", state, got, err)
		}
	}
	broken, _, _ := testGames(t, "")
	broken.systemctl = func(...string) (string, error) { return "", errors.New("timeout") }
	if got, err := broken.LoadGames(); err != nil || got.Service.Error == "" {
		t.Fatalf("%+v, %v", got, err)
	}
	games, _, _ := testGames(t, unitOff)
	dir, _, err := statedir.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, statedir.RecoveryBackupName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := games.LoadGames(); err != nil || !got.Blocked {
		t.Fatalf("%+v, %v", got, err)
	}
}
