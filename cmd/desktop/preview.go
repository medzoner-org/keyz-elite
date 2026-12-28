package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/statedir"
)

const (
	previewOptIn       = "KEYZ_DESKTOP_PREVIEW"
	previewBudget      = 15*time.Second + engine.RetryBudget
	cancelReadBudget   = 3*time.Second + engine.RetryBudget
	recoveryBackupName = statedir.RecoveryBackupName
)

var errRecoveryPending = errors.New("existing or inaccessible recovery backup; consult the `keyz restore` procedure")

type desktopOperation uint8

const (
	previewOperation desktopOperation = iota + 1
	applyOperation
	undoOperation
)

type PreviewOutcome string

const (
	previewRestored  PreviewOutcome = "restored"
	previewCancelled PreviewOutcome = "cancelled"
)

func (k *Keyboard) CanPreview() bool {
	return os.Getenv(previewOptIn) == "1" && hidpolicy.Check(hidpolicy.Write) == nil
}

// AnimationPreviewState reports the device conditions for the animation
// previews. It carries no profile, report or file path.
type AnimationPreviewState struct {
	Allowed  bool                `json:"allowed"`
	Speed    keyz.AnimationSpeed `json:"speed"`
	Colorful bool                `json:"colorful"`
}

// ReadAnimation reads the connected keyboard without changing it and reports
// whether speed and multicolor previews are permitted here.
func (k *Keyboard) ReadAnimation() (state AnimationPreviewState, err error) {
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return AnimationPreviewState{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyboardReadBudget)
	defer cancel()
	device, err := k.openConnected(ctx)
	if err != nil {
		return AnimationPreviewState{}, err
	}
	defer func() { err = errors.Join(err, device.Close()) }()
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return AnimationPreviewState{}, err
	}
	observation, allowed, err := profile.CanPreviewAnimation()
	if err != nil {
		return AnimationPreviewState{}, err
	}
	if !allowed {
		return AnimationPreviewState{}, nil
	}
	return AnimationPreviewState{Allowed: true, Speed: observation.Speed, Colorful: observation.Colorful}, nil
}

func (k *Keyboard) PreviewEffect(name string) (PreviewOutcome, error) {
	change, err := keyz.EffectChange(name)
	if err != nil {
		return "", err
	}
	return k.previewChange(change)
}

// PreviewSpeed previews one speed tier for five seconds through the same
// guarded pipeline as PreviewEffect; nothing is applied permanently.
func (k *Keyboard) PreviewSpeed(tier keyz.AnimationSpeed) (PreviewOutcome, error) {
	change, err := keyz.SpeedPreview(tier)
	if err != nil {
		return "", err
	}
	return k.previewChange(change)
}

// PreviewColorful previews the multicolor flag for five seconds through the
// same guarded pipeline as PreviewEffect; nothing is applied permanently.
func (k *Keyboard) PreviewColorful(enabled bool) (PreviewOutcome, error) {
	return k.previewChange(keyz.ColorfulPreview(enabled))
}

// previewChange is the single write path of every preview: policy, opt-in,
// one operation at a time, recovery backup, verification and restoration.
func (k *Keyboard) previewChange(change keyz.Change) (outcome PreviewOutcome, err error) {
	if err := hidpolicy.Check(hidpolicy.Write); err != nil {
		return "", err
	}
	if !k.CanPreview() {
		return "", errors.New("hardware preview disabled: start with KEYZ_DESKTOP_PREVIEW=1")
	}
	ctx, finish, err := k.beginPreview()
	if err != nil {
		return "", err
	}
	defer finish()
	path, err := k.recovery()
	if err != nil {
		return "", err
	}
	device, err := k.openConnected(ctx)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, device.Close()) }()
	return previewEffect(ctx, device, path, change)
}

func (k *Keyboard) beginPreview() (context.Context, func(), error) {
	return k.beginOperation(previewOperation)
}

func (k *Keyboard) beginOperation(kind desktopOperation) (context.Context, func(), error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.closing {
		return nil, nil, errors.New("the configurator is closing")
	}
	if k.cancelActive != nil {
		return nil, nil, errors.New("a hardware operation is already in progress")
	}
	ctx, cancel := context.WithTimeout(context.Background(), previewBudget)
	k.cancelActive = cancel
	k.operation = kind
	k.operationDone = make(chan struct{})
	return ctx, func() {
		cancel()
		k.mu.Lock()
		defer k.mu.Unlock()
		k.cancelActive = nil
		k.operation = 0
		close(k.operationDone)
		k.operationDone = nil
	}, nil
}

// CancelPreview requests a verified rollback; it never closes the HID fd
// while the preview owns the session.
func (k *Keyboard) CancelPreview() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.operation != previewOperation || k.cancelActive == nil {
		return false
	}
	k.cancelActive()
	return true
}

// requestClose prevents a Wails call already queued from starting a preview
// after the application has decided it can close.
func (k *Keyboard) requestClose() <-chan struct{} {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.closing = true
	if k.cancelActive != nil {
		k.cancelActive()
	}
	return k.operationDone
}

func previewEffect(ctx context.Context, device keyboardSession, path string, change keyz.Change) (PreviewOutcome, error) {
	baseline, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Refuse an unsupported change before the backup exists: no write has
	// happened, so the domain reason reaches the caller unchanged.
	if _, err := change.Apply(baseline); err != nil {
		return "", err
	}
	if err := engine.SaveBackup(path, baseline); err != nil {
		return "", errors.New("pre-backup not created; check the recovery directory. No write performed")
	}
	result := previewRestored
	if err := engine.PreviewLighting(ctx, device, path, change); err != nil {
		interrupted := errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
		if !interrupted || !isBaselinePresent(ctx, device, baseline) {
			if change.PreviewOnly() {
				return "", fmt.Errorf("animation preview not confirmed; keep the backup and verify the current profile before retrying: %w", err)
			}
			return "", fmt.Errorf("preview not confirmed; keep the backup and consult the `keyz restore` procedure: %w", err)
		}
		result = previewCancelled
	}
	if err := os.Remove(path); err != nil {
		return "", errors.New("original profile confirmed, but the backup could not be removed")
	}
	return result, nil
}

func isBaselinePresent(ctx context.Context, device keyboardSession, baseline keyz.Profile) bool {
	verifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancelReadBudget)
	defer cancel()
	current, err := engine.ReadProfile(verifyCtx, device)
	return err == nil && current == baseline
}

func recoveryPath() (string, error) {
	dir, err := stateDirectory()
	if err != nil {
		return "", errors.New("a private recovery directory owned by the user is required")
	}
	// All writes reserve the same path via SaveBackup's atomic no-replace
	// publication. Also retain compatibility with earlier preview builds.
	if statedir.RecoveryPending(dir) {
		return "", errRecoveryPending
	}
	return filepath.Join(dir, recoveryBackupName), nil
}

func stateDirectory() (string, error) {
	dir, _, err := statedir.Open()
	return dir, err
}
