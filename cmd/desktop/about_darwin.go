package main

import (
	"errors"

	"golang.org/x/sys/unix"
)

const (
	standardState  = "Library/Application Support/keyz-elite-400"
	standardConfig = ""
)

func systemName() string { return "macOS " + sysctl("kern.osproductversion") }

func kernelRelease() string { return sysctl("kern.osrelease") }

func sysctl(name string) string {
	value, err := unix.Sysctl(name)
	if err != nil {
		return ""
	}
	return value
}

// configDir only holds game rules, which are only supported on Linux.
func configDir() (string, error) { return "", errors.ErrUnsupported }
