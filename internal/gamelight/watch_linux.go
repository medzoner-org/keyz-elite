package gamelight

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/statedir"
)

const (
	pollInterval = 3 * time.Second
	deviceBudget = 10*time.Second + engine.RetryBudget
	// maxRestoreWrites bounds the writes when the keyboard never confirms one.
	maxRestoreWrites = 3

	lockName = "game-lighting.lock"
)

// ErrRunning means that another watcher uses the same state directory.
var ErrRunning = errors.New("keyz games watch is already running")

var (
	errDesktopPending = errors.New("a lighting change from the desktop app is pending: undo it there, or follow its recovery procedure")
	errNotConfirmed   = errors.New("the keyboard never confirmed the original lighting; its copy is kept for the next run")
)

// Watcher keeps the lighting of the running game. The original and applied
// profiles are saved in Dir before any write, so that a later run can restore
// the lighting after a crash. Failures which wrote nothing are retried at each
// poll, since a keyboard can be unplugged or used by another program.
type Watcher struct {
	Rules Rules
	// Load reads the rules again between two games. Optional.
	Load    func() (Rules, error)
	Dir     string
	Running func() ([]AppID, error)
	// Keyboard opens the only keyboard, exclusively, and calls use.
	Keyboard func(ctx context.Context, use func(engine.Transport) error) error
	Log      io.Writer

	active        AppID // Zero when no listed game is handled.
	restoreWrites int   // Without confirmation.
	last          string
}

// Run polls until ctx ends, then restores the original lighting.
func (w *Watcher) Run(ctx context.Context) (err error) {
	lock, err := w.lock()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	w.logf("Watching %d game(s). Press Ctrl+C to stop.", len(w.Rules))
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if err := w.step(ctx); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			if err := w.restore(context.WithoutCancel(ctx)); err != nil {
				return fmt.Errorf("original lighting not restored; run keyz games watch again: %w", err)
			}
			return nil
		case <-ticker.C:
		}
	}
}

func (w *Watcher) lock() (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(w.Dir, lockName), os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, fmt.Errorf("game lighting lock: %w", err)
	}
	err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil {
		return file, nil
	}
	if errors.Is(err, unix.EAGAIN) {
		err = ErrRunning
	}
	return nil, errors.Join(err, file.Close())
}

// step returns only errors which must stop the watcher. The first listed game
// keeps its lighting until it closes, even if another one starts.
func (w *Watcher) step(ctx context.Context) error {
	if w.active != 0 {
		running, err := w.Running()
		if err != nil {
			w.logf("%v", err)
			return nil
		}
		if slices.Contains(running, w.active) {
			return nil
		}
	}
	if err := w.restore(ctx); err != nil {
		if errors.Is(err, errNotConfirmed) {
			return err
		}
		w.logf("Original lighting not restored yet: %v", err)
		return nil
	}
	w.active = 0
	running, err := w.Running()
	if err != nil {
		w.logf("%v", err)
		return nil
	}
	w.reload()
	next := slices.IndexFunc(running, func(id AppID) bool { _, listed := w.Rules[id]; return listed })
	if next >= 0 {
		w.start(ctx, running[next])
	}
	return nil
}

// reload keeps the previous rules when the new ones cannot be read.
func (w *Watcher) reload() {
	if w.Load == nil {
		return
	}
	rules, err := w.Load()
	if err != nil {
		w.logf("Games not reloaded: %v", err)
		return
	}
	if maps.Equal(rules, w.Rules) {
		return
	}
	w.Rules = rules
	w.logf("Games reloaded: watching %d game(s).", len(rules))
}

func (w *Watcher) start(ctx context.Context, id AppID) {
	writes, err := w.withKeyboard(ctx, func(ctx context.Context, device *countedDevice) error {
		return w.apply(ctx, device, w.Rules[id])
	})
	if err != nil {
		w.logf("Game %d: lighting not confirmed: %v", id, err)
	}
	if err != nil && writes == 0 {
		return
	}
	// After a failed write, wait for the game to close instead of repeating it.
	w.active = id
	if err == nil {
		w.logf("Game %d: lighting applied.", id)
	}
}

func (w *Watcher) apply(ctx context.Context, device *countedDevice, setting Setting) error {
	if statedir.RecoveryPending(w.Dir) {
		return errDesktopPending
	}
	original, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	change, err := setting.Change()
	if err != nil {
		return err
	}
	applied, err := change.Apply(original)
	if err != nil || applied == original {
		return err
	}
	entry := journal{original: original, applied: applied}
	if err := entry.save(w.Dir); err != nil {
		return err
	}
	err = engine.ReplaceLighting(ctx, device, original, applied)
	if device.writes == 0 {
		// The keyboard was not touched: a change seen now is the user's.
		return errors.Join(err, removeJournal(w.Dir))
	}
	if err != nil {
		return err
	}
	entry.confirmed = true
	return entry.save(w.Dir)
}

// restore does nothing without a journal.
func (w *Watcher) restore(ctx context.Context) error {
	if _, err := os.Lstat(filepath.Join(w.Dir, journalName)); errors.Is(err, fs.ErrNotExist) {
		w.restoreWrites = 0
		return nil
	}
	if w.restoreWrites >= maxRestoreWrites {
		return errNotConfirmed
	}
	writes, err := w.withKeyboard(ctx, func(ctx context.Context, device *countedDevice) error {
		// Read under the device lock: Release may have ended this session.
		entry, err := loadJournal(w.Dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return w.restoreEntry(ctx, device, entry)
	})
	w.restoreWrites += writes
	if err != nil && w.restoreWrites >= maxRestoreWrites {
		return errors.Join(errNotConfirmed, err)
	}
	if err != nil {
		return err
	}
	w.restoreWrites = 0
	return nil
}

func (w *Watcher) restoreEntry(ctx context.Context, device *countedDevice, entry journal) error {
	// The desktop can undo its change back to the game lighting: wait for it.
	if statedir.RecoveryPending(w.Dir) {
		return errDesktopPending
	}
	// A failed restore can leave anything: on disk, a difference is no longer
	// known to be the user's choice. Saved first, so that the engine checks the
	// keyboard right before writing.
	if entry.confirmed {
		unconfirmed := entry
		unconfirmed.confirmed = false
		if err := unconfirmed.save(w.Dir); err != nil {
			return err
		}
	}
	err := engine.RestoreIfUnchanged(ctx, device, entry.original, entry.applied)
	if err == nil {
		w.logf("Original lighting restored.")
		return removeJournal(w.Dir)
	}
	if !errors.Is(err, engine.ErrChanged) {
		if entry.confirmed && device.writes == 0 {
			return errors.Join(err, entry.save(w.Dir)) // Nothing was attempted.
		}
		return err
	}
	if entry.confirmed {
		w.logf("The lighting was changed during the game: left as it is.")
		return removeJournal(w.Dir)
	}
	// Nobody can tell who made this change: keep the original for the user.
	backup := filepath.Join(w.Dir, statedir.RecoveryBackupName)
	if err := engine.SaveBackup(backup, entry.original); err != nil {
		return err
	}
	w.logf("Unexpected lighting left as it is. The original is kept in %s.", backup)
	return removeJournal(w.Dir)
}

// countedDevice tells whether an operation may have changed the keyboard.
type countedDevice struct {
	engine.Transport
	writes int
}

func (d *countedDevice) Send(ctx context.Context, report keyz.Report) error {
	if report != keyz.IdentityQuery().Report() && report != keyz.ProfileQuery().Report() {
		d.writes++
	}
	return d.Transport.Send(ctx, report)
}

func (w *Watcher) withKeyboard(ctx context.Context, use func(context.Context, *countedDevice) error) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, deviceBudget)
	defer cancel()
	var device countedDevice
	err := w.Keyboard(ctx, func(transport engine.Transport) error {
		device.Transport = transport
		return use(ctx, &device)
	})
	return device.writes, err
}

// logf skips a message repeated at each poll.
func (w *Watcher) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if line == w.last {
		return
	}
	w.last = line
	fmt.Fprintln(w.Log, line)
}
