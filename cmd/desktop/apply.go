package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/hidraw"
	"keyz-elite-400/internal/keyz"
)

// Stable bridge errors for failures before a device write. Do not send an
// underlying filesystem error to the renderer for these cases.
var (
	errLightingAccess     = errors.New("lighting-access-denied")
	errLightingNoKeyboard = errors.New("lighting-no-wired-keyboard")
	errLightingPending    = errors.New("lighting-recovery-pending")
	errLightingFailed     = errors.New("lighting-apply-unconfirmed")
	errDrawingNotSaved    = errors.New("lighting-drawing-not-saved")
	errNoWiredKeyboard    = errors.New("no wired KEYZ keyboard detected")
	errOpeningWiredHID    = errors.New("opening wired KEYZ HID")
)

// appliedLighting is an in-process receipt. The disk file remains usable for
// manual recovery after exit, but does not permit automatic undo on reconnect.
type appliedLighting struct {
	path       string
	connection hidraw.Connection
	original   keyz.Profile
	target     keyz.Profile
	kind       lightingKind
}

type lightingKind uint8

const (
	effectLighting lightingKind = iota + 1
	brightnessLighting
	perKeyLighting
)

// CanApplyEffect reports policy, not device availability.
func (k *Keyboard) CanApplyEffect() bool { return checkLightingPolicy() == nil }

// CanReplaceStored reports whether keys, macros and per-key colors can be sent.
func (k *Keyboard) CanReplaceStored() bool { return k.checkReplacePolicy() == nil }

// AllowReplace records the consent of the user until the app closes. Each write still
// has its own confirmation in the interface. It returns false if KEYZ_HID_MODE
// forbids writes.
func (k *Keyboard) AllowReplace() bool {
	k.replaceAllowed.Store(true)
	return k.CanReplaceStored()
}

func (k *Keyboard) ApplyEffect(name string) (bool, error) {
	changed, err := k.applyEffect(name)
	slog.Info("hardware effect application", "confirmed", err == nil, "changed", changed)
	return changed, publicApplyError(err)
}

// ApplyBrightness changes only the brightness of the currently active effect.
func (k *Keyboard) ApplyBrightness(level int) (bool, error) {
	if level < 0 || level > 100 {
		return false, errLightingFailed
	}
	change, err := keyz.BrightnessChange(keyz.Brightness(level))
	if err != nil {
		return false, publicApplyError(err)
	}
	changed, err := k.applyLighting(change, brightnessLighting)
	slog.Info("hardware brightness application", "confirmed", err == nil, "changed", changed)
	return changed, publicApplyError(err)
}

// AdjustBrightness continues a successfully verified brightness change.
func (k *Keyboard) AdjustBrightness(level int) (bool, error) {
	if level < 0 || level > 100 {
		return false, errLightingFailed
	}
	if _, err := keyz.BrightnessChange(keyz.Brightness(level)); err != nil {
		return false, errLightingFailed
	}
	if err := checkLightingPolicy(); err != nil {
		return false, publicApplyError(err)
	}
	ctx, finish, err := k.beginOperation(applyOperation)
	if err != nil {
		return false, publicApplyError(err)
	}
	defer finish()
	changed, err := k.adjustBrightness(ctx, keyz.Brightness(level))
	slog.Info("hardware brightness adjustment", "confirmed", err == nil, "changed", changed)
	return changed, publicApplyError(err)
}

func publicApplyError(err error) error {
	switch err {
	case nil, errLightingAccess, errLightingNoKeyboard, errLightingPending, errDrawingNotSaved:
		return err
	default:
		return errLightingFailed
	}
}

// UndoEffect also restores brightness changes made through ApplyBrightness.
// The existing binding name is kept for frontend compatibility.
func (k *Keyboard) UndoEffect() (bool, error) {
	err := k.undoEffect()
	slog.Info("hardware lighting undo", "confirmed", err == nil)
	if err != nil {
		return false, errors.New("lighting-undo-unconfirmed")
	}
	return true, nil
}

func (k *Keyboard) applyEffect(name string) (bool, error) {
	change, err := keyz.EffectChange(name)
	if err != nil {
		return false, err
	}
	return k.applyLighting(change, effectLighting)
}

func (k *Keyboard) applyLighting(change keyz.Change, kind lightingKind) (bool, error) {
	if err := checkLightingPolicy(); err != nil {
		return false, err
	}
	ctx, finish, err := k.beginOperation(applyOperation)
	if err != nil {
		return false, err
	}
	defer finish()
	path, err := k.newRecovery()
	if err != nil {
		return false, err
	}
	device, connection, err := k.openForApply(ctx)
	if err != nil {
		return false, err
	}
	defer closeEffectSession(device)
	baseline, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return false, err
	}
	target, err := change.Apply(baseline)
	if err != nil || target == baseline {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := engine.SaveBackup(path, baseline); err != nil {
		return false, errors.New("could not create the recovery backup; no write performed")
	}
	if err := engine.ApplyLighting(ctx, device, path, change); err != nil {
		return false, errors.Join(errors.New("lighting change not confirmed; keep the backup"), err)
	}
	k.applied = appliedLighting{path: path, connection: connection, original: baseline, target: target, kind: kind}
	return true, nil
}

func (k *Keyboard) newRecovery() (string, error) {
	path, err := k.recovery()
	if errors.Is(err, errRecoveryPending) {
		return "", errLightingPending
	}
	return path, err
}

func (k *Keyboard) openForApply(ctx context.Context) (keyboardSession, hidraw.Connection, error) {
	device, err := k.openConnected(ctx)
	if errors.Is(err, errOpeningWiredHID) && errors.Is(err, os.ErrPermission) {
		return nil, "", errLightingAccess
	}
	if errors.Is(err, errNoWiredKeyboard) {
		return nil, "", errLightingNoKeyboard
	}
	if err != nil {
		return nil, "", err
	}
	connection := device.Connection()
	if connection == "" {
		closeEffectSession(device)
		return nil, "", errors.New("could not identify the HID connection; no write performed")
	}
	return device, connection, nil
}

func (k *Keyboard) adjustBrightness(ctx context.Context, level keyz.Brightness) (bool, error) {
	receipt := k.applied
	if receipt.path == "" || receipt.kind != brightnessLighting {
		return false, errors.New("no verified brightness change to continue")
	}
	device, err := k.openConnected(ctx)
	if err != nil {
		return false, err
	}
	defer closeEffectSession(device)
	if device.Connection() != receipt.connection {
		return false, errors.New("the keyboard was reconnected; keep the backup")
	}
	target, err := engine.AdjustBrightness(ctx, device, receipt.path, receipt.original, receipt.target, level)
	if err != nil {
		return false, err
	}
	k.applied.target = target
	return target != receipt.target, nil
}

func (k *Keyboard) undoEffect() error {
	if err := checkLightingPolicy(); err != nil {
		return err
	}
	ctx, finish, err := k.beginOperation(undoOperation)
	if err != nil {
		return err
	}
	defer finish()
	recovery := k.applied
	if recovery.path == "" {
		return errors.New("no lighting change applied in this session")
	}
	device, err := k.openConnected(ctx)
	if err != nil {
		return err
	}
	defer closeEffectSession(device)
	if device.Connection() != recovery.connection {
		return errors.New("the keyboard was reconnected; keep the backup and see the `keyz restore` instructions")
	}
	if err := engine.UndoLighting(ctx, device, recovery.path, recovery.original, recovery.target); err != nil {
		return err
	}
	if err := os.Remove(recovery.path); err != nil {
		return errors.New("original profile confirmed, but the backup could not be removed")
	}
	k.applied = appliedLighting{}
	return nil
}

func closeEffectSession(device keyboardSession) {
	if err := device.Close(); err != nil {
		slog.Warn("HID session close unconfirmed")
	}
}

// checkLightingPolicy covers effects and brightness: they are confirmed in the
// interface, backed up and reversible.
func checkLightingPolicy() error { return hidpolicy.Check(hidpolicy.Write) }

// checkReplacePolicy covers what cannot be backed up: stored keys, macros and
// per-key colors. It also requires the consent given through AllowReplace.
func (k *Keyboard) checkReplacePolicy() error {
	if err := hidpolicy.Check(hidpolicy.Write); err != nil {
		return err
	}
	if !k.replaceAllowed.Load() {
		return errors.New("replacing data stored in the keyboard was not allowed")
	}
	return nil
}

func (k *Keyboard) openConnected(ctx context.Context) (keyboardSession, error) {
	node, err := k.keyboardPath()
	if err != nil {
		return nil, err
	}
	if node == "" {
		return nil, errNoWiredKeyboard
	}
	device, err := k.open(ctx, node)
	if err != nil {
		return nil, errors.Join(errOpeningWiredHID, err)
	}
	return device, nil
}
