package engine

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/keyz"
)

const (
	backupFormat = "keyz-filaire-profile-v1"
	backupLimit  = 1024
)

type backup struct {
	Format     string `json:"format"`
	ProfileHex string `json:"profile_hex"`
}

// SaveBackup creates a new, private v1 snapshot. It never
// replaces an existing path, and the caller must keep it until recovery.
func SaveBackup(path string, profile keyz.Profile) (err error) {
	if _, err := profile.Status(); err != nil {
		return fmt.Errorf("profile cannot be restored: %w", err)
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("creating the backup: %w", err)
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	f, err := os.CreateTemp(dir.Name(), ".keyz-profile.*")
	if err != nil {
		return fmt.Errorf("creating the temporary file: %w", err)
	}
	defer func() {
		err = errors.Join(err, os.Remove(f.Name()))
	}()
	if err := errors.Join(writeBackup(f, profile), f.Close()); err != nil {
		return err
	}
	// Publish only a complete file and do not replace any existing path.
	if err := os.Link(f.Name(), path); err != nil {
		return fmt.Errorf("publishing the backup: %w", err)
	}
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("backup persistence not confirmed: %w", err)
	}
	return nil
}

func writeBackup(f *os.File, profile keyz.Profile) error {
	snapshot := backup{Format: backupFormat, ProfileHex: hex.EncodeToString(profile[:])}
	if err := json.NewEncoder(f).Encode(snapshot); err != nil {
		return fmt.Errorf("writing the backup: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("syncing the backup: %w", err)
	}
	return nil
}

// CheckBackup validates the path before a device is opened. Load still
// validates the actual descriptor because the path can change in between.
func CheckBackup(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("backup unavailable: %w", err)
	}
	return checkBackupInfo(info)
}

func checkBackupInfo(info os.FileInfo) error {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("a private backup file is required")
	}
	if info.Size() == 0 || info.Size() > backupLimit {
		return errors.New("unexpected backup file size")
	}
	return nil
}

func loadBackup(path string) (keyz.Profile, error) {
	var profile keyz.Profile
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return profile, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return profile, err
	}
	if err := checkBackupInfo(info); err != nil {
		return profile, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, backupLimit+1))
	if err != nil {
		return profile, err
	}
	if len(raw) > backupLimit {
		return profile, errors.New("backup file too large")
	}
	var snapshot backup
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return profile, errors.New("invalid backup JSON")
	}
	if snapshot.Format != backupFormat || len(snapshot.ProfileHex) != hex.EncodedLen(len(profile)) {
		return profile, errors.New("unexpected backup format or size")
	}
	if _, err := hex.Decode(profile[:], []byte(snapshot.ProfileHex)); err != nil {
		return keyz.Profile{}, errors.New("invalid hexadecimal profile")
	}
	return profile, profile.Validate()
}
