package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/gamelight"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/statedir"
)

// KeepLighting accepts the current lighting: the pending recovery backup is set
// aside, never deleted, so that other changes and game lighting can proceed. It
// also resolves a backup left by an earlier session. It reads the keyboard but
// never writes to it, so it needs no hardware write opt-in.
func (k *Keyboard) KeepLighting() (bool, error) {
	err := k.keepLighting()
	slog.Info("hardware lighting kept", "confirmed", err == nil)
	if err != nil {
		return false, errors.New("lighting-not-kept")
	}
	return true, nil
}

func (k *Keyboard) keepLighting() error {
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return err
	}
	ctx, finish, err := k.beginOperation(applyOperation)
	if err != nil {
		return err
	}
	defer finish()
	device, err := k.openConnected(ctx)
	if err != nil {
		return err
	}
	defer closeEffectSession(device)
	// An unreadable or unknown lighting must keep its way back.
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	if _, err := profile.Status(); err != nil {
		return err
	}
	dir, err := stateDirectory()
	if err != nil {
		return err
	}
	if err := setRecoveryAside(dir, time.Now()); err != nil {
		return err
	}
	k.applied = appliedLighting{}
	return nil
}

func setRecoveryAside(dir string, now time.Time) error {
	prefix := filepath.Join(dir, "previous-lighting-"+now.Format("20060102-150405.000000000"))
	// A running game keeps the user's choice when it closes.
	return gamelight.Release(dir, prefix+"-game.json", func() error {
		for i, name := range statedir.RecoveryNames() {
			aside := fmt.Sprintf("%s-%d.json", prefix, i)
			err := unix.Renameat2(unix.AT_FDCWD, filepath.Join(dir, name), unix.AT_FDCWD, aside, unix.RENAME_NOREPLACE)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}
