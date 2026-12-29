package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"keyz-elite-400/internal/gamelight"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/privatefile"
	"keyz-elite-400/internal/statedir"
	"keyz-elite-400/internal/steamlib"
)

const (
	gamesFileName = "games.json"
	gamesService  = "keyz-games.service"
	// Stopping the service can wait for the keyboard, see its unit file.
	serviceBudget = 135 * time.Second
	// serviceSettle lets a service which fails at once report it.
	serviceSettle = 500 * time.Millisecond
)

// GamesService is the state of the background service.
type GamesService struct {
	Installed bool `json:"installed"`
	Enabled   bool `json:"enabled"` // Starts with the session.
	Active    bool `json:"active"`
	// Error is set when the state could not be read.
	Error string `json:"error"`
}

// GamesSnapshot is what the interface shows. Revision is empty without a file.
type GamesSnapshot struct {
	Revision string `json:"revision"`
	Document string `json:"document"`
	// Error is set when the games file exists but cannot be used.
	Error     string          `json:"error"`
	Installed []steamlib.Game `json:"installed"`
	Service   GamesService    `json:"service"`
	// Blocked means that a pending lighting recovery prevents game lighting.
	Blocked bool `json:"blocked"`
}

// Games edits the games file and controls the user service which applies it.
// It never opens the keyboard.
type Games struct {
	mu          sync.Mutex
	controlling atomic.Bool // A service change is in progress.
	configDir   func() (string, error)
	installed   func() []steamlib.Game
	systemctl   func(args ...string) (string, error)
	settle      time.Duration
	library     []steamlib.Game // Read by LoadGames only.
}

func newGames() *Games {
	return &Games{
		configDir: configDir,
		installed: func() []steamlib.Game {
			home, err := os.UserHomeDir()
			if err != nil {
				return []steamlib.Game{}
			}
			return steamlib.Installed(home)
		},
		systemctl: userSystemctl,
		settle:    serviceSettle,
	}
}

func configDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "keyz-elite-400"), nil
}

func userSystemctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serviceBudget)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		detail := strings.TrimSpace(string(exit.Stderr))
		err = fmt.Errorf("%w: %s", err, detail[:min(len(detail), 300)])
	}
	return string(out), err
}

// LoadGames reads the games file, the installed games and the service state.
func (g *Games) LoadGames() (GamesSnapshot, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.library = g.installed()
	return g.snapshot(), nil
}

// SaveGames replaces the games file if it still has the rules identified by
// revision. A running service reads them before the next game.
func (g *Games) SaveGames(revision, document string) (GamesSnapshot, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	rules, err := gamelight.Decode(strings.NewReader(document))
	if err != nil {
		return GamesSnapshot{}, err
	}
	current, _, err := g.load()
	if err != nil {
		return GamesSnapshot{}, err
	}
	if current != revision {
		return GamesSnapshot{}, errors.New("the games file was changed elsewhere: reload it first")
	}
	if err := g.write(rules); err != nil {
		return GamesSnapshot{}, err
	}
	return g.snapshot(), nil
}

// SetGamesService starts the service now and at each login, or stops it.
func (g *Games) SetGamesService(enabled bool) (GamesSnapshot, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !enabled {
		if err := g.control("disable", "--now"); err != nil {
			return GamesSnapshot{}, err
		}
		if state := g.service(); state.Error != "" || state.Active || state.Enabled {
			return GamesSnapshot{}, errors.New("the service is not confirmed off")
		}
		return g.snapshot(), nil
	}
	if err := hidpolicy.Check(hidpolicy.Write); err != nil {
		return GamesSnapshot{}, err
	}
	if revision, _, err := g.load(); err != nil || revision == "" {
		return GamesSnapshot{}, errors.Join(errors.New("save the games first"), err)
	}
	if err := g.control("enable", "--now"); err != nil {
		return GamesSnapshot{}, err
	}
	// systemctl succeeds even if the service stops right after starting.
	if state := g.service(); !state.Active || !state.Enabled {
		return GamesSnapshot{}, errors.New("the service is not confirmed on: see journalctl --user -u keyz-games")
	}
	return g.snapshot(), nil
}

// changing tells that closing the window now would interrupt a service change.
func (g *Games) changing() bool { return g.controlling.Load() }

func (g *Games) control(args ...string) error {
	g.controlling.Store(true)
	defer g.controlling.Store(false)
	if _, err := g.systemctl(append(args, gamesService)...); err != nil {
		return fmt.Errorf("systemctl --user %s: %w", args[0], err)
	}
	time.Sleep(g.settle)
	return nil
}

func (g *Games) service() GamesService {
	out, err := g.systemctl("show", "--property=LoadState,UnitFileState,ActiveState", gamesService)
	if errors.Is(err, exec.ErrNotFound) {
		return GamesService{}
	}
	if err != nil {
		return GamesService{Error: err.Error()}
	}
	properties := map[string]string{}
	for line := range strings.Lines(out) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		properties[name] = value
	}
	return GamesService{
		Installed: properties["LoadState"] == "loaded",
		Enabled:   properties["UnitFileState"] == "enabled",
		Active:    properties["ActiveState"] == "active",
	}
}

// snapshot never fails: the service can be stopped whatever the games file is.
func (g *Games) snapshot() GamesSnapshot {
	revision, document, err := g.load()
	snapshot := GamesSnapshot{Revision: revision, Document: document, Installed: g.library, Service: g.service()}
	if err != nil {
		snapshot.Error = err.Error()
	}
	state, _, err := statedir.Open()
	snapshot.Blocked = err != nil || statedir.RecoveryPending(state)
	return snapshot
}

// load returns an empty revision and no game when there is no file.
func (g *Games) load() (revision, document string, err error) {
	dir, err := g.configDir()
	if err != nil {
		return "", "", err
	}
	path := filepath.Join(dir, gamesFileName)
	rules, err := gamelight.Load(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if _, linkErr := os.Lstat(path); missing && linkErr == nil {
		return "", "", errors.New("games file: the link leads nowhere")
	}
	if err != nil && !missing {
		return "", "", fmt.Errorf("games file: %w", err)
	}
	raw, err := rules.Encode()
	if err != nil || missing {
		return "", string(raw), err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), string(raw), nil
}

func (g *Games) write(rules gamelight.Rules) error {
	raw, err := rules.Encode()
	if err != nil {
		return err
	}
	dir, err := g.configDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// A link is kept: its target is replaced.
	path := filepath.Join(dir, gamesFileName)
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	return privatefile.Replace(root, filepath.Base(path), raw)
}
