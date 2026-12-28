package main

import (
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	standardState  = ".local/state/keyz-elite-400"
	standardConfig = ".config/keyz-elite-400"
	osReleaseLimit = 64 << 10
)

func systemName() string { return releaseName("/etc/os-release") }

func releaseName(path string) string {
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
