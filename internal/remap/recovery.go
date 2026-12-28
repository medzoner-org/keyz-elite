package remap

import (
	"context"
	"errors"
	"fmt"

	"keyz-elite-400/internal/inputplan"
)

type RecoveryState uint8
type RecoveryConsent uint8

const ConfirmRecovery RecoveryConsent = 1

var ErrRecoveryConsent = errors.New("explicit recovery confirmation is required")

const (
	RecoveryUnverified RecoveryState = iota
	RecoveryAlreadyRestored
	RecoveryRequiresConfirmation
)

// InspectRecovery checks the values from a previously validated journal. It
// assumes the caller has already matched the journal to the exact device
// instance held by the transport. A match to the preview value is not evidence
// of ownership. This method cannot restore mappings or arm Undo.
func (e *Engine) InspectRecovery(ctx context.Context, plan inputplan.RemapPlan) (RecoveryState, error) {
	if !e.mu.TryLock() {
		return RecoveryUnverified, ErrBusy
	}
	defer e.mu.Unlock()
	return e.inspectRecovery(ctx, plan)
}

func (e *Engine) inspectRecovery(ctx context.Context, plan inputplan.RemapPlan) (RecoveryState, error) {
	state := RecoveryAlreadyRestored
	for _, change := range plan.Changes {
		current, err := e.read(ctx, change.Interface, plan.ScanCode)
		if err != nil {
			return RecoveryUnverified, fmt.Errorf("%w: %w", ErrRestoreUnverified, err)
		}
		if current == change.Before {
			continue
		}
		if current != change.After {
			return RecoveryUnverified, conflict(change.Interface, current, change.Before)
		}
		state = RecoveryRequiresConfirmation
	}
	if err := ctx.Err(); err != nil {
		return RecoveryUnverified, fmt.Errorf("%w: %w", ErrRestoreUnverified, err)
	}
	return state, nil
}

// RestoreRecovery is an explicit recovery operation on a previously validated
// journal and its independently verified original instance. It never removes
// or updates the journal. It stops on a conflict or unconfirmed write, rather
// than reapplying the preview or assuming an error had no effect.
func (e *Engine) RestoreRecovery(ctx context.Context, plan inputplan.RemapPlan, consent RecoveryConsent) error {
	if consent != ConfirmRecovery {
		return ErrRecoveryConsent
	}
	if !e.mu.TryLock() {
		return ErrBusy
	}
	defer e.mu.Unlock()
	if e.hasPending() {
		return ErrActive
	}
	state, err := e.inspectRecovery(ctx, plan)
	if err != nil || state == RecoveryAlreadyRestored {
		return err
	}
	for _, change := range plan.Changes {
		if err := e.check(ctx, change.Interface, plan.ScanCode, change.Before); err != nil {
			return errors.Join(ErrRestoreUnverified, err)
		}
	}
	for _, change := range plan.Changes {
		if err := e.recoverOne(ctx, plan.ScanCode, change); err != nil {
			return errors.Join(ErrRestoreUnverified, err)
		}
	}
	state, err = e.inspectRecovery(ctx, plan)
	if err != nil || state != RecoveryAlreadyRestored {
		return errors.Join(ErrRestoreUnverified, err)
	}
	return nil
}

func (e *Engine) recoverOne(ctx context.Context, scan inputplan.ScanCode, change inputplan.RemapChange) error {
	current, err := e.read(ctx, change.Interface, scan)
	if err != nil || current == change.Before {
		return err
	}
	if current != change.After {
		return conflict(change.Interface, current, change.After)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	writeErr := e.write(ctx, change.Interface, scan, change.Before)
	observed, readErr := e.read(context.WithoutCancel(ctx), change.Interface, scan)
	if readErr != nil {
		return errors.Join(writeErr, readErr)
	}
	if observed != change.Before {
		return errors.Join(writeErr, conflict(change.Interface, observed, change.Before))
	}
	return writeErr
}
