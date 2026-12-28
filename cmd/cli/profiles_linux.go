package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/dct"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/localprofile"
)

const profileUsage = "Usage: keyz profile create NAME EFFECT PERCENTAGE | profile import PATH | profile import-dct NAME PROFILE_DCT\n" + historyUsage

// profileCommand never enters hardware discovery. Exported JSON goes to
// stdout, allowing the caller to choose and version its own local files.
func profileCommand(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "history" {
		return historyCommand(args[1:], out)
	}
	profile, err := readProfileArgs(args)
	if err != nil {
		return err
	}
	return exportProfile(out, profile)
}

func exportProfile(out io.Writer, profile localprofile.Profile) error {
	data, err := profile.Export()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(data))
	return err
}

func readProfileArgs(args []string) (localprofile.Profile, error) {
	if len(args) == 2 && args[0] == "import" && usablePath(args[1]) {
		return importProfile(args[1])
	}
	if len(args) == 3 && args[0] == "import-dct" && usablePath(args[2]) {
		return importDCT(localprofile.Name(args[1]), args[2])
	}
	if len(args) != 4 || args[0] != "create" {
		return localprofile.Profile{}, errors.New(profileUsage)
	}
	level, err := parsePercentage(args[3])
	if err != nil {
		return localprofile.Profile{}, err
	}
	return localprofile.Profile{
		Name:   localprofile.Name(args[1]),
		Effect: localprofile.Effect(args[2]),
		Level:  keyz.Brightness(level),
	}, nil
}

// writableByOthers lists the permissions refused on a local profile.
const writableByOthers os.FileMode = 0o022

func importProfile(path string) (localprofile.Profile, error) {
	data, err := readRegular(path, localprofile.MaxBytes, writableByOthers)
	if err != nil {
		return localprofile.Profile{}, fmt.Errorf("local profile: %w", err)
	}
	return localprofile.Import(data)
}

// importDCT accepts any permissions: the file often comes from a Windows disk.
func importDCT(name localprofile.Name, path string) (localprofile.Profile, error) {
	data, err := readRegular(path, dct.MaxBytes, 0)
	if err != nil {
		return localprofile.Profile{}, fmt.Errorf("DCT file: %w", err)
	}
	return dct.Import(data, name)
}

// readRegular checks the path before opening it, so that a device node is never
// opened, then the opened file before reading it. It reads at most one byte more
// than limit, so that the caller can refuse a file which is too large.
func readRegular(path string, limit int64, forbidden os.FileMode) (data []byte, err error) {
	entry, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !entry.Mode().IsRegular() {
		return nil, errors.New("a regular file is required")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("a regular file is required")
	}
	if info.Mode().Perm()&forbidden != 0 {
		return nil, errors.New("the file must not be writable by other users")
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}
