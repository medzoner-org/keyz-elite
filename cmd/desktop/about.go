package main

import (
	"os"
	"path/filepath"
	"slices"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/statedir"
)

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
		System:  systemName(),
		Kernel:  kernelRelease(),
		Desktop: known("XDG_CURRENT_DESKTOP", "MATE", "GNOME", "ubuntu:GNOME", "KDE", "XFCE", "X-Cinnamon", "LXQt", "LXDE", "Budgie:GNOME", "Unity", "sway", "Hyprland", "COSMIC"),
		Session: known("XDG_SESSION_TYPE", "x11", "wayland", "tty"),
		HIDMode: known(hidpolicy.Environment, "enabled", "read-only", "off"),
		State:   location(statedir.Path, standardState),
		Config:  location(configDir, standardConfig),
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
	return "~/" + filepath.ToSlash(standard)
}
