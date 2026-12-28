// Package steamlib lists installed Steam games from Steam's own local files.
package steamlib

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	maxFile      = 64 << 10 // A manifest starts with the fields used here.
	maxLibraries = 32
	maxEntries   = 5000 // Per library.
	maxManifests = 2000 // In total.
	maxName      = 200
)

// Game is one installed application. Name comes from Steam: treat it as text.
type Game struct {
	ID   uint32 `json:"id"`
	Name string `json:"name"`
}

// roots are the usual Steam directories below the home directory.
var roots = []string{
	".var/app/com.valvesoftware.Steam/.local/share/Steam",
	".local/share/Steam",
	".steam/steam",
	"snap/steam/common/.local/share/Steam",
}

// Compatibility tools are installed like games.
var toolPrefixes = []string{"Proton ", "Steam Linux Runtime", "Steamworks Common Redistributables"}

var entry = regexp.MustCompile(`(?m)^\s*"([^"]+)"\s+("(?:[^"\\]|\\.)*")`)

// Installed lists games by name. What cannot be read is skipped: a library can
// be on an unmounted disk.
func Installed(home string) []Game {
	seen := map[uint32]bool{}
	games := []Game{}
	for _, manifest := range manifests(libraries(home)) {
		game, ok := readManifest(manifest)
		if !ok || seen[game.ID] {
			continue
		}
		seen[game.ID] = true
		games = append(games, game)
	}
	slices.SortFunc(games, func(a, b Game) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return games
}

func libraries(home string) []string {
	found := []string{}
	for _, root := range roots {
		root = filepath.Join(home, root)
		found = append(found, root)
		for _, value := range read(filepath.Join(root, "steamapps", "libraryfolders.vdf"))["path"] {
			if filepath.IsAbs(value) {
				found = append(found, value)
			}
		}
	}
	return found[:min(len(found), maxLibraries)]
}

func manifests(libraries []string) []string {
	found := []string{}
	for _, library := range libraries {
		apps := filepath.Join(library, "steamapps")
		for _, name := range names(apps) {
			if strings.HasPrefix(name, "appmanifest_") && strings.HasSuffix(name, ".acf") {
				found = append(found, filepath.Join(apps, name))
			}
		}
	}
	return found[:min(len(found), maxManifests)]
}

func names(path string) []string {
	dir, err := os.OpenFile(path, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer dir.Close()
	found, _ := dir.Readdirnames(maxEntries) // What was read before an error is usable.
	return found
}

func readManifest(path string) (Game, bool) {
	fields := read(path)
	ids, names := fields["appid"], fields["name"]
	if len(ids) == 0 || len(names) == 0 {
		return Game{}, false
	}
	id, err := strconv.ParseUint(ids[0], 10, 32)
	name := strings.TrimSpace(names[0])
	tool := slices.ContainsFunc(toolPrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
	return Game{ID: uint32(id), Name: name}, err == nil && id != 0 && name != "" && len(name) <= maxName && !tool
}

// read returns the values of each key in a Steam text file, at any depth.
func read(path string) map[string][]string {
	// O_NONBLOCK keeps a FIFO from hanging the caller.
	file, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxFile))
	if err != nil {
		return nil
	}
	found := map[string][]string{}
	for _, match := range entry.FindAllSubmatch(raw, -1) {
		if value, err := strconv.Unquote(string(match[2])); err == nil {
			found[string(match[1])] = append(found[string(match[1])], value)
		}
	}
	return found
}
