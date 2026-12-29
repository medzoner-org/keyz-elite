package main

import (
	"context"
	"errors"
	"log/slog"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
)

// PerKeyResult reports whether UndoEffect can restore the previous profile.
// The previous per-key colors can never be restored.
type PerKeyResult struct {
	Undoable bool `json:"undoable"`
}

// ApplyPerKey records the drawing, then overwrites the bank-zero colors.
func (k *Keyboard) ApplyPerKey(drawing keyz.Drawing) (PerKeyResult, error) {
	err := k.applyPerKey(drawing)
	slog.Info("hardware per-key application", "confirmed", err == nil)
	if err != nil {
		return PerKeyResult{}, publicApplyError(err)
	}
	return PerKeyResult{Undoable: k.applied.kind == perKeyLighting}, nil
}

// SentDrawings lists the drawings sent to the keyboard, latest first.
func (k *Keyboard) SentDrawings() ([]SentDrawing, error) {
	sent, err := k.loadDrawings()
	if err != nil {
		slog.Warn("per-key drawing history unreadable")
		return nil, errors.New("drawing-history-unavailable")
	}
	return sent, nil
}

func (k *Keyboard) applyPerKey(drawing keyz.Drawing) error {
	if _, err := drawing.Report(); err != nil {
		return err
	}
	if err := k.checkReplacePolicy(); err != nil {
		return err
	}
	ctx, finish, err := k.beginOperation(applyOperation)
	if err != nil {
		return err
	}
	defer finish()
	if k.applied.kind == perKeyLighting {
		return k.resendPerKey(ctx, drawing)
	}
	return k.sendPerKey(ctx, drawing)
}

func (k *Keyboard) sendPerKey(ctx context.Context, drawing keyz.Drawing) error {
	path, err := k.newRecovery()
	if err != nil {
		return err
	}
	device, connection, err := k.openForApply(ctx)
	if err != nil {
		return err
	}
	defer closeEffectSession(device)
	baseline, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	target, err := baseline.WithSelfDefine()
	if err != nil {
		return err
	}
	if err := k.recordDrawing(drawing); err != nil {
		return err
	}
	// Already showing per-key colors: there is no other profile to restore.
	if target == baseline {
		_, err := engine.ApplyPerKey(ctx, device, baseline, drawing)
		return err
	}
	if err := engine.SaveBackup(path, baseline); err != nil {
		return errors.New("could not create the recovery backup; no write performed")
	}
	if _, err := engine.ApplyPerKey(ctx, device, baseline, drawing); err != nil {
		return errors.Join(errors.New("per-key colors not confirmed; keep the backup"), err)
	}
	k.applied = appliedLighting{path: path, connection: connection, original: baseline, target: target, kind: perKeyLighting}
	return nil
}

// resendPerKey keeps the first backup while the user refines a drawing.
func (k *Keyboard) resendPerKey(ctx context.Context, drawing keyz.Drawing) error {
	device, connection, err := k.openForApply(ctx)
	if err != nil {
		return err
	}
	defer closeEffectSession(device)
	if connection != k.applied.connection {
		return errors.New("the keyboard was reconnected; keep the backup")
	}
	current, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	if current != k.applied.target {
		return engine.ErrChanged
	}
	if err := k.recordDrawing(drawing); err != nil {
		return err
	}
	_, err = engine.ApplyPerKey(ctx, device, current, drawing)
	return err
}
