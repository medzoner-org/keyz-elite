// Package remap coordinates reversible keymap changes on a simulated keyboard.
package remap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"keyz-elite-400/internal/inputplan"
)

// Transport is scoped to one verified keyboard. Each call must reject stale or
// ambiguous identities: IDs cannot be reused for a different interface instance.
// Calls must respect context deadlines; a failed write may have taken effect
// before returning, but must not take effect later.
type Transport interface {
	Read(context.Context, inputplan.InterfaceID, inputplan.ScanCode) (inputplan.KeyCode, error)
	// Check confirms the scancode is writable with the requested key code,
	// without mutating state.
	Check(context.Context, inputplan.InterfaceID, inputplan.ScanCode, inputplan.KeyCode) error
	Write(context.Context, inputplan.InterfaceID, inputplan.ScanCode, inputplan.KeyCode) error
}

var (
	ErrBusy              = errors.New("another remap operation is in progress")
	ErrActive            = errors.New("undo the previous remap first")
	ErrConflict          = errors.New("mapping changed outside the remap")
	ErrUnconfirmed       = errors.New("mapping write not confirmed")
	ErrRestoreUnverified = errors.New("restoration not verified")
)

const callTimeout = 250 * time.Millisecond

// Engine owns at most one reversible change. Use one engine per transport.
// Read-before-write detects conflicts, not an atomic compare-and-swap;
// concurrent changes to the exact same value cannot be distinguished.
type Engine struct {
	transport Transport
	mu        sync.Mutex
	plan      inputplan.RemapPlan
	pending   [2]bool
}

func New(transport Transport) *Engine {
	return &Engine{transport: transport}
}

// Apply is the unjournaled entry point for simulation only. It reads and
// checks both interfaces before any write. On a partial
// failure, it attempts restoration even if the caller cancelled. It returns the
// plan once preflight succeeds; an error calls for checking restoration status.
func (e *Engine) Apply(ctx context.Context, ids [2]inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode) (inputplan.RemapPlan, error) {
	return e.apply(ctx, ids, scan, target, nil)
}

// ApplyJournaled records the exact preflight plan before allowing any write.
// The callback must publish a durable, exclusive journal or return an error.
// This operation never removes the journal, even if no mapping was changed.
func (e *Engine) ApplyJournaled(ctx context.Context, ids [2]inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode, record func(inputplan.RemapPlan) error) (inputplan.RemapPlan, error) {
	if record == nil {
		return inputplan.RemapPlan{}, errors.New("missing recovery journal writer")
	}
	return e.apply(ctx, ids, scan, target, record)
}

func (e *Engine) apply(ctx context.Context, ids [2]inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode, record func(inputplan.RemapPlan) error) (inputplan.RemapPlan, error) {
	if !e.mu.TryLock() {
		return inputplan.RemapPlan{}, ErrBusy
	}
	defer e.mu.Unlock()
	if e.hasPending() {
		return inputplan.RemapPlan{}, ErrActive
	}
	plan, err := e.prepare(ctx, ids, scan, target)
	if err != nil {
		return inputplan.RemapPlan{}, err
	}
	if err := ctx.Err(); err != nil {
		return inputplan.RemapPlan{}, err
	}
	if record != nil {
		if err := record(plan); err != nil {
			return inputplan.RemapPlan{}, fmt.Errorf("publish remap recovery journal: %w", err)
		}
	}
	e.plan = plan
	for i := range plan.Changes {
		if err := e.applyOne(ctx, i); err != nil {
			return plan, e.abort(ctx, errors.Join(err, ctx.Err()))
		}
	}
	// Recheck the pair after the last write: the first interface may have
	// changed while the second was being updated. This is not atomic.
	for i, change := range plan.Changes {
		current, err := e.read(ctx, change.Interface, plan.ScanCode)
		if err != nil {
			return plan, e.abort(ctx, errors.Join(ErrUnconfirmed, err))
		}
		if current != change.After {
			e.pending[i] = false
			return plan, e.abort(ctx, conflict(change.Interface, current, change.After))
		}
	}
	if err := ctx.Err(); err != nil {
		return plan, e.abort(ctx, err)
	}
	return plan, nil
}

func (e *Engine) prepare(ctx context.Context, ids [2]inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode) (inputplan.RemapPlan, error) {
	if ids[0] == ids[1] {
		return inputplan.RemapPlan{}, errors.New("ambiguous interface identities")
	}
	for _, id := range ids {
		if id == "" || strings.TrimSpace(string(id)) != string(id) {
			return inputplan.RemapPlan{}, errors.New("empty or untrimmed interface identity")
		}
	}
	var snapshots [2]inputplan.InterfaceSnapshot
	for i, id := range ids {
		code, err := e.read(ctx, id, scan)
		if err != nil {
			return inputplan.RemapPlan{}, err
		}
		snapshots[i] = inputplan.InterfaceSnapshot{ID: id, Mappings: map[inputplan.ScanCode]inputplan.KeyCode{scan: code}}
	}
	plan, err := inputplan.PlanRemap(snapshots[:], scan, target)
	if err != nil {
		return inputplan.RemapPlan{}, err
	}
	for _, id := range ids {
		if err := e.check(ctx, id, scan, target); err != nil {
			return inputplan.RemapPlan{}, err
		}
	}
	return plan, nil
}

func (e *Engine) check(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode, code inputplan.KeyCode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := e.transport.Check(call, id, scan, code); err != nil {
		return fmt.Errorf("check %s: %w", id, err)
	}
	return nil
}

func (e *Engine) applyOne(ctx context.Context, i int) error {
	change := e.plan.Changes[i]
	current, err := e.read(ctx, change.Interface, e.plan.ScanCode)
	if err != nil {
		return err
	}
	if current != change.Before {
		return conflict(change.Interface, current, change.Before)
	}
	if current == change.After {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	e.pending[i] = true // Even a write that reports failure may have landed.
	writeErr := e.write(ctx, change.Interface, e.plan.ScanCode, change.After)
	observed, readErr := e.read(ctx, change.Interface, e.plan.ScanCode)
	if readErr != nil {
		return errors.Join(writeErr, ErrUnconfirmed, readErr)
	}
	if observed == change.After {
		return writeErr
	}
	e.pending[i] = false // A known divergence must never be reclaimed.
	if observed == change.Before {
		return errors.Join(writeErr, fmt.Errorf("%s: %w", change.Interface, ErrUnconfirmed))
	}
	return errors.Join(writeErr, conflict(change.Interface, observed, change.After))
}

// Undo restores only mappings still attributable to this engine. Once started,
// it checks both pending mappings even if cancelled. A verified restoration is
// never written again; an unverified one remains eligible for an explicit Undo.
func (e *Engine) Undo(ctx context.Context) error {
	if !e.mu.TryLock() {
		return ErrBusy
	}
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		if e.hasPending() {
			return errors.Join(ErrRestoreUnverified, err)
		}
		return err
	}
	return e.restore(context.WithoutCancel(ctx), false)
}

func (e *Engine) abort(ctx context.Context, cause error) error {
	if !e.hasPending() {
		return cause
	}
	return errors.Join(cause, e.restore(context.WithoutCancel(ctx), true))
}

func (e *Engine) hasPending() bool {
	return e.pending[0] || e.pending[1]
}

// The fixed pair and per-call deadlines bound cleanup independently of the
// caller. A fault on one interface does not prevent checking the other.
func (e *Engine) restore(ctx context.Context, checkAll bool) error {
	var result error
	for i := len(e.plan.Changes) - 1; i >= 0; i-- {
		if !checkAll && !e.pending[i] {
			continue
		}
		result = errors.Join(result, e.restoreOne(ctx, i))
	}
	return result
}

func (e *Engine) restoreOne(ctx context.Context, i int) error {
	change := e.plan.Changes[i]
	current, err := e.read(ctx, change.Interface, e.plan.ScanCode)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRestoreUnverified, err)
	}
	if current == change.Before {
		e.pending[i] = false
		return nil
	}
	if !e.pending[i] || current != change.After {
		e.pending[i] = false
		return conflict(change.Interface, current, change.Before)
	}

	writeErr := e.write(ctx, change.Interface, e.plan.ScanCode, change.Before)
	observed, readErr := e.read(ctx, change.Interface, e.plan.ScanCode)
	if readErr != nil {
		return errors.Join(writeErr, fmt.Errorf("%w: %w", ErrRestoreUnverified, readErr))
	}
	e.pending[i] = observed == change.After
	if observed == change.Before {
		return writeErr
	}
	if e.pending[i] {
		return errors.Join(writeErr, fmt.Errorf("%s: %w", change.Interface, ErrRestoreUnverified))
	}
	return errors.Join(writeErr, ErrRestoreUnverified, conflict(change.Interface, observed, change.Before))
}

func (e *Engine) read(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode) (inputplan.KeyCode, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	current, err := e.transport.Read(call, id, scan)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", id, err)
	}
	return current, nil
}

func (e *Engine) write(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode, code inputplan.KeyCode) error {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := e.transport.Write(call, id, scan, code); err != nil {
		return fmt.Errorf("write %s: %w", id, err)
	}
	return nil
}

func conflict(id inputplan.InterfaceID, observed, expected inputplan.KeyCode) error {
	return fmt.Errorf("%s: %w (read %d, expected %d)", id, ErrConflict, observed, expected)
}
