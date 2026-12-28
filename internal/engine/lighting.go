package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"keyz-elite-400/internal/keyz"
)

const previewDuration = 5 * time.Second

// ApplyLighting persists one supported change, restoring the backup if a
// write fails or is interrupted and its exact result is still present.
func ApplyLighting(ctx context.Context, device Transport, path string, change keyz.Change) error {
	if change.PreviewOnly() {
		return errors.New("this change is only supported as a preview")
	}
	return changeLighting(ctx, device, path, change, 0)
}

// PreviewLighting applies one supported change and restores it after five
// seconds or on interruption, unless another change is detected.
func PreviewLighting(ctx context.Context, device Transport, path string, change keyz.Change) error {
	return changeLighting(ctx, device, path, change, previewDuration)
}

// AdjustBrightness changes the last verified profile without replacing its
// original backup. Failure rolls back only to the last verified profile,
// never over a third-party change.
func AdjustBrightness(ctx context.Context, device Transport, path string, original, applied keyz.Profile, level keyz.Brightness) (keyz.Profile, error) {
	baseline, err := loadBackup(path)
	if err != nil {
		return keyz.Profile{}, fmt.Errorf("unreadable backup: %w", err)
	}
	if baseline != original {
		return keyz.Profile{}, ErrChanged
	}
	change, err := keyz.BrightnessChange(level)
	if err != nil {
		return keyz.Profile{}, err
	}
	target, err := change.Apply(applied)
	if err != nil {
		return keyz.Profile{}, err
	}
	if err := original.CanRestoreFrom(target); err != nil {
		return keyz.Profile{}, err
	}
	if err := writeLighting(ctx, device, applied, target, 0); err != nil {
		return keyz.Profile{}, err
	}
	return target, nil
}

// ApplyPerKey overwrites the bank-zero colors, then shows them. Only the
// profile is verified and rolled back: the previous colors are lost for good.
func ApplyPerKey(ctx context.Context, device Transport, baseline keyz.Profile, drawing keyz.Drawing) (keyz.Profile, error) {
	colors, err := drawing.Report()
	if err != nil {
		return keyz.Profile{}, err
	}
	target, err := baseline.WithSelfDefine()
	if err != nil {
		return keyz.Profile{}, err
	}
	current, err := ReadProfile(ctx, device)
	if err != nil {
		return keyz.Profile{}, err
	}
	if current != baseline {
		return keyz.Profile{}, ErrChanged
	}
	if err := errors.Join(device.Send(ctx, colors), wait(ctx, writeDelay)); err != nil {
		return keyz.Profile{}, fmt.Errorf("per-key colors not confirmed: %w", err)
	}
	if err := writeLighting(ctx, device, baseline, target, 0); err != nil {
		return keyz.Profile{}, err
	}
	return target, nil
}

// ReplaceLighting writes target only over baseline, and rolls back a write which
// is not confirmed. The caller keeps its own copy of baseline.
func ReplaceLighting(ctx context.Context, device Transport, baseline, target keyz.Profile) error {
	return writeLighting(ctx, device, baseline, target, 0)
}

// RestoreIfUnchanged writes original only over applied, and returns ErrChanged
// for any other lighting. Unlike UndoLighting, it ignores and keeps the flag
// which the keyboard changes by itself.
func RestoreIfUnchanged(ctx context.Context, device Transport, original, applied keyz.Profile) error {
	current, err := ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	target := original.WithStateOf(current)
	if current == target {
		return nil
	}
	if current != applied.WithStateOf(current) {
		return ErrChanged
	}
	if err := target.CanRestoreFrom(current); err != nil {
		return err
	}
	report, err := keyz.WriteReport(target)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The final readback decides, even if the write failed or was interrupted.
	sendErr := device.Send(ctx, report)
	verifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), verifyBudget)
	defer cancel()
	if err := wait(verifyCtx, writeDelay); err != nil {
		return errors.Join(sendErr, err)
	}
	final, err := readStable(verifyCtx, device)
	if err != nil {
		return fmt.Errorf("restore not confirmed: %w", errors.Join(sendErr, err))
	}
	if final != target.WithStateOf(final) {
		return errors.Join(errors.New("restore not confirmed: unexpected profile"), sendErr)
	}
	return nil
}

func changeLighting(ctx context.Context, device Transport, path string, change keyz.Change, duration time.Duration) error {
	baseline, err := loadBackup(path)
	if err != nil {
		return fmt.Errorf("unreadable backup: %w", err)
	}
	target, err := change.Apply(baseline)
	if err != nil {
		return err
	}
	return writeLighting(ctx, device, baseline, target, duration)
}

func writeLighting(ctx context.Context, device Transport, baseline, target keyz.Profile, duration time.Duration) error {
	current, err := ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	if current != baseline {
		return fmt.Errorf("%w; create a backup of the current state", ErrChanged)
	}
	if target == baseline {
		return nil
	}
	report, err := keyz.WriteReport(target)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	sendErr := device.Send(ctx, report)
	verifyErr := checkWrite(ctx, device, target)
	result := errors.Join(sendErr, verifyErr, ctx.Err())
	if result == nil && duration == 0 {
		return nil
	}
	if result == nil {
		result = wait(ctx, duration)
	}
	return errors.Join(result, rollbackLighting(ctx, device, baseline, target))
}

func checkWrite(ctx context.Context, device Transport, expected keyz.Profile) error {
	verifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), verifyBudget)
	defer cancel()
	return verifyProfile(verifyCtx, device, expected)
}

func rollbackLighting(ctx context.Context, device Transport, baseline, target keyz.Profile) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), verifyBudget)
	defer cancel()
	if err := selectRollback(cleanup, device, baseline, target); err != nil {
		return fmt.Errorf("rollback not confirmed; keep the backup: %w", err)
	}
	return nil
}

func selectRollback(ctx context.Context, device Transport, baseline, target keyz.Profile) error {
	current, err := readStable(ctx, device)
	if err != nil {
		return err
	}
	if current == baseline {
		return nil
	}
	if current != target {
		return ErrChanged
	}
	report, err := keyz.WriteReport(baseline)
	if err != nil {
		return err
	}
	sendErr := device.Send(ctx, report)
	return errors.Join(sendErr, checkWrite(ctx, device, baseline))
}
