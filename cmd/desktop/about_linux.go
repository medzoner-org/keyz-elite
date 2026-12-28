package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/statedir"
)

const osReleaseLimit = 64 << 10

// AboutDetails can be shared in a bug report: environment values are reduced to
// known or harmless ones, and paths to the default locations.
type AboutDetails struct {
	Build   buildinfo.Info `json:"build"`
	System  string         `json:"system"`
	Kernel  string         `json:"kernel"`
	Desktop string         `json:"desktop"`
	Session string         `json:"session"`
	HIDMode string         `json:"hid_mode"`
	State   string         `json:"state_dir"`
	Config  string         `json:"config_dir"`
}

// About describes the program and its environment. It neither opens a device
// nor creates a directory.
type About struct{}

// Details returns empty fields for what cannot be read.
func (*About) Details() AboutDetails {
	return AboutDetails{
		Build:   buildinfo.Read(),
		System:  systemName("/etc/os-release"),
		Kernel:  kernelRelease(),
		Desktop: known("XDG_CURRENT_DESKTOP", "MATE", "GNOME", "ubuntu:GNOME", "KDE", "XFCE", "X-Cinnamon", "LXQt", "LXDE", "Budgie:GNOME", "Unity", "sway", "Hyprland", "COSMIC"),
		Session: known("XDG_SESSION_TYPE", "x11", "wayland", "tty"),
		HIDMode: known(hidpolicy.Environment, "enabled", "read-only", "off"),
		State:   location(statedir.Path, ".local/state/keyz-elite-400"),
		Config:  location(configDir, ".config/keyz-elite-400"),
	}
}

// known never repeats an unexpected value.
func known(name string, values ...string) string {
	value := os.Getenv(name)
	if value == "" || slices.Contains(values, value) {
		return value
	}
	return "other"
}

// location shows a path only if it is the default one below the home directory.
func location(resolve func() (string, error), standard string) string {
	path, err := resolve()
	if err != nil {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || path != filepath.Join(home, standard) {
		return "custom location"
	}
	return "~/" + standard
}

func systemName(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, osReleaseLimit))
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(raw)) {
		value, found := strings.CutPrefix(strings.TrimSpace(line), "PRETTY_NAME=")
		if !found {
			continue
		}
		if name, err := strconv.Unquote(value); err == nil {
			return name
		}
		return value
	}
	return ""
}

func kernelRelease() string {
	var name unix.Utsname
	if err := unix.Uname(&name); err != nil {
		return ""
	}
	return unix.ByteSliceToString(name.Release[:])
}
