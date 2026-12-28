package evdevremap

import (
	"context"
	"errors"
	"path/filepath"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

// remapTransaction is intentionally private and only wired to tests.
// The path and boot identity must come from trusted application state, not
// from user-selected devices or fields in the journal.
type remapTransaction struct {
	kernel      kernel
	sysRoot     string
	devRoot     string
	journalPath string
	bootID      string
}

func (tx remapTransaction) applyAndUndo(ctx context.Context) error {
	return tx.preview(ctx, nil)
}

func (tx remapTransaction) preview(ctx context.Context, observe func(context.Context) error) error {
	return tx.withLease(ctx, func(lease *evdevjournal.Lease) error {
		return tx.applyLocked(ctx, lease, observe)
	})
}

func (tx remapTransaction) applyLocked(ctx context.Context, lease *evdevjournal.Lease, observe func(context.Context) error) error {
	return tx.withPair(ctx, func(t *Transport) (err error) {
		instance, err := t.recoveryIdentity(tx.bootID)
		if err != nil {
			return err
		}
		ids := [2]inputplan.InterfaceID{inputplan.InterfaceID(t.nodes[0].name), inputplan.InterfaceID(t.nodes[1].name)}
		engine := remap.New(t)
		_, err = engine.ApplyJournaled(ctx, ids, capsScan, inputplan.KeyF5, func(plan inputplan.RemapPlan) error {
			return lease.Create(filepath.Base(tx.journalPath), instance, plan)
		})
		if err != nil {
			return err
		}
		// Keep the lease through rollback, including on cancellation.
		defer func() {
			err = errors.Join(err, engine.Undo(context.WithoutCancel(ctx)), ctx.Err())
		}()
		if observe == nil {
			return nil
		}
		return observe(ctx)
	})
}

func (tx remapTransaction) restore(ctx context.Context, consent remap.RecoveryConsent) error {
	if consent != remap.ConfirmRecovery {
		return remap.ErrRecoveryConsent
	}
	return tx.withLease(ctx, func(lease *evdevjournal.Lease) error {
		entry, err := lease.Load(filepath.Base(tx.journalPath))
		if err != nil {
			return err
		}
		t, err := openRecoveryPair(ctx, tx.kernel, tx.sysRoot, tx.devRoot, tx.bootID, entry, remapAccess)
		if err != nil {
			return err
		}
		return restoreOpened(ctx, t, tx.bootID, entry, consent)
	})
}

func restoreOpened(ctx context.Context, t *Transport, bootID string, entry evdevjournal.Entry, consent remap.RecoveryConsent) (err error) {
	defer func() { err = errors.Join(err, t.Close()) }()
	if err := t.verifyRecoveryEntry(bootID, entry); err != nil {
		return err
	}
	return remap.New(t).RestoreRecovery(ctx, entry.Plan, consent)
}

// closeRestored is explicit and separate from recovery. It performs a fresh
// read-only inspection under the same lock used by simulated apply/restore.
func (tx remapTransaction) closeRestored(ctx context.Context) error {
	return tx.withLease(ctx, func(lease *evdevjournal.Lease) error {
		return lease.Finalize(filepath.Base(tx.journalPath), func(entry evdevjournal.Entry) error {
			state, err := inspectRecovery(ctx, tx.kernel, tx.sysRoot, tx.devRoot, tx.bootID, entry)
			if err != nil {
				return err
			}
			if state != remap.RecoveryAlreadyRestored {
				return remap.ErrRestoreUnverified
			}
			return ctx.Err()
		})
	})
}

func (tx remapTransaction) withLease(ctx context.Context, operation func(*evdevjournal.Lease) error) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	lease, err := evdevjournal.Acquire(filepath.Dir(tx.journalPath))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	return operation(lease)
}

func (tx remapTransaction) withPair(ctx context.Context, operation func(*Transport) error) (err error) {
	t, err := openTransport(ctx, tx.kernel, tx.sysRoot, tx.devRoot)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	return operation(t)
}
