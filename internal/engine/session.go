// Package engine coordinates operations on one exclusively opened KEYZ device.
package engine

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"

	"keyz-elite-400/internal/keyz"
)

// Transport is held exclusively by the caller for the entire operation.
type Transport interface {
	Send(context.Context, keyz.Report) error
	Receive(context.Context) ([]byte, error)
}

var (
	ErrUnstable = errors.New("the two profile reads differ")
	ErrChanged  = errors.New("the profile changed; write refused")
)

const (
	readDelay    = 30 * time.Millisecond
	writeDelay   = 100 * time.Millisecond
	verifyBudget = 2*time.Second + RetryBudget

	// readAttempts bounds how often one query is sent. Only queries are repeated.
	readAttempts = 3
	retryDelay   = 100 * time.Millisecond
)

// RetryBudget is what a deadline must add to survive two transfers which time
// out: Linux reports each one after five seconds and cannot be interrupted.
const RetryBudget = 10 * time.Second

func Identify(ctx context.Context, device Transport) error {
	reply, err := exchange(ctx, device, keyz.IdentityQuery())
	if err != nil {
		return fmt.Errorf("identification: %w", err)
	}
	return keyz.ParseIdentity(reply)
}

func ReadProfile(ctx context.Context, device Transport) (keyz.Profile, error) {
	if err := Identify(ctx, device); err != nil {
		return keyz.Profile{}, err
	}
	return readStable(ctx, device)
}

// Restore permits an isolated rollback, never an arbitrary profile upload. The
// flag managed by the keyboard keeps its current value.
func Restore(ctx context.Context, device Transport, path string) error {
	baseline, err := loadBackup(path)
	if err != nil {
		return fmt.Errorf("unreadable backup: %w", err)
	}
	return restore(ctx, device, baseline, restoreTarget{})
}

// UndoLighting only restores a backup if both it and the exact profile
// produced by the caller are still valid. It refuses any intervening change.
func UndoLighting(ctx context.Context, device Transport, path string, original, applied keyz.Profile) error {
	baseline, err := loadBackup(path)
	if err != nil {
		return fmt.Errorf("unreadable backup: %w", err)
	}
	if baseline != original {
		return errors.New("the original backup changed; no write performed")
	}
	return restore(ctx, device, baseline, restoreTarget{exact: true, profile: applied})
}

type restoreTarget struct {
	exact   bool
	profile keyz.Profile
}

func restore(ctx context.Context, device Transport, baseline keyz.Profile, target restoreTarget) error {
	current, err := ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	if target.exact && current != baseline && current != target.profile {
		return ErrChanged
	}
	if !target.exact {
		baseline = baseline.WithStateOf(current)
	}
	if err := baseline.CanRestoreFrom(current); err != nil {
		return err
	}
	if current == baseline {
		return nil
	}
	report, err := keyz.WriteReport(baseline)
	if err != nil {
		return err
	}
	latest, err := readStable(ctx, device)
	if err != nil {
		return err
	}
	if latest != current {
		return ErrChanged
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// A failed or interrupted SET may still have reached the device. Read
	// back even after cancellation, but never send a second write.
	sendErr := device.Send(ctx, report)
	verifyErr := checkWrite(ctx, device, baseline)
	if verifyErr != nil {
		return fmt.Errorf("restore not confirmed; keep the backup: %w",
			errors.Join(sendErr, ctx.Err(), verifyErr))
	}
	if err := errors.Join(sendErr, ctx.Err()); err != nil {
		return fmt.Errorf("profile restored and read back, but the operation was interrupted or failed: %w", err)
	}
	return nil
}

func verifyProfile(ctx context.Context, device Transport, expected keyz.Profile) error {
	if err := wait(ctx, writeDelay); err != nil {
		return err
	}
	profile, err := readStable(ctx, device)
	if err != nil {
		return err
	}
	if profile != expected {
		return errors.New("the profile read back does not match the expected profile")
	}
	return nil
}

func readStable(ctx context.Context, device Transport) (keyz.Profile, error) {
	first, err := read(ctx, device)
	if err != nil {
		return keyz.Profile{}, err
	}
	second, err := read(ctx, device)
	if err != nil {
		return keyz.Profile{}, err
	}
	if first != second {
		return keyz.Profile{}, ErrUnstable
	}
	return first, nil
}

func read(ctx context.Context, device Transport) (keyz.Profile, error) {
	reply, err := exchange(ctx, device, keyz.ProfileQuery())
	if err != nil {
		return keyz.Profile{}, fmt.Errorf("profile read: %w", err)
	}
	return keyz.ParseProfile(reply)
}

// exchange sends a query again when the USB transfer times out, as can happen
// behind a hub. A write is never repeated: a timeout does not prove that the
// keyboard ignored it.
func exchange(ctx context.Context, device Transport, query keyz.Query) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		reply, err := exchangeOnce(ctx, device, query)
		if !errors.Is(err, syscall.ETIMEDOUT) {
			return reply, err
		}
		if attempt == readAttempts {
			return nil, errors.Join(err, ctx.Err())
		}
		if waitErr := wait(ctx, time.Duration(attempt)*retryDelay); waitErr != nil {
			return nil, errors.Join(err, waitErr)
		}
	}
}

func exchangeOnce(ctx context.Context, device Transport, query keyz.Query) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := device.Send(ctx, query.Report()); err != nil {
		return nil, err
	}
	if err := wait(ctx, readDelay); err != nil {
		return nil, err
	}
	return device.Receive(ctx)
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
