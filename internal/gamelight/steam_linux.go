package gamelight

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// maxCommandLine is enough for the launcher path and the arguments after it.
const maxCommandLine = 8 << 10

// Running lists the Steam games of the current user, in ascending order. It
// only reads command lines below proc, normally /proc: Steam starts each game,
// native or Proton, under "reaper SteamLaunch AppId=N".
func Running(proc string) ([]AppID, error) {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	games := []AppID{}
	for _, entry := range entries {
		if _, err := strconv.ParseUint(entry.Name(), 10, 32); err != nil {
			continue
		}
		// A process can end at any time: skip what cannot be read.
		info, err := entry.Info()
		if err != nil || !ownedByUser(info) {
			continue
		}
		if id, ok := launchedGame(commandLine(filepath.Join(proc, entry.Name(), "cmdline"))); ok {
			games = append(games, id)
		}
	}
	slices.Sort(games)
	return slices.Compact(games), nil
}

func ownedByUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid())
}

func commandLine(path string) []string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxCommandLine))
	if err != nil {
		return nil
	}
	return strings.Split(string(raw), "\x00")
}

// launchedGame accepts "reaper SteamLaunch AppId=N -- ...", possibly behind
// "steam-launch-wrapper --", and nothing else.
func launchedGame(args []string) (AppID, bool) {
	if len(args) > 2 && filepath.Base(args[0]) == "steam-launch-wrapper" && args[1] == "--" {
		args = args[2:]
	}
	if len(args) < 4 || filepath.Base(args[0]) != "reaper" || args[1] != "SteamLaunch" || args[3] != "--" {
		return 0, false
	}
	digits, found := strings.CutPrefix(args[2], "AppId=")
	if !found {
		return 0, false
	}
	id, err := strconv.ParseUint(digits, 10, 32)
	return AppID(id), err == nil && id != 0
}
