package main

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

const (
	standardState  = `AppData\Local\keyz-elite-400`
	standardConfig = ""
)

func systemName() string { return "Windows" }

func kernelRelease() string {
	version := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", version.MajorVersion, version.MinorVersion, version.BuildNumber)
}

// configDir only holds game rules, which are not supported on Windows.
func configDir() (string, error) { return "", errors.ErrUnsupported }
