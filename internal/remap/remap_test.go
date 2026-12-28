package remap_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

const (
	main      inputplan.InterfaceID = "main"
	secondary inputplan.InterfaceID = "secondary"
	caps      inputplan.ScanCode    = 0x70039
	other     inputplan.ScanCode    = 0x7003e
	third     inputplan.KeyCode     = 64 // F6, set by another actor
)

var (
	interfaces = [2]inputplan.InterfaceID{main, secondary}
	fault      = errors.New("fake evdev failure")
)

type operation struct {
	kind string
	id   inputplan.InterfaceID
	code inputplan.KeyCode
}

type fakeEvdev struct {
	t     *testing.T
	table map[inputplan.InterfaceID]map[inputplan.ScanCode]inputplan.KeyCode
	calls []operation
	hook  func(context.Context, operation) error
}

func keyboard(t *testing.T) *fakeEvdev {
	t.Helper()
	return &fakeEvdev{t: t, table: map[inputplan.InterfaceID]map[inputplan.ScanCode]inputplan.KeyCode{
		main:      {caps: inputplan.KeyCapsLock, other: inputplan.KeyF5},
		secondary: {caps: inputplan.KeyCapsLock, other: inputplan.KeyF5},
	}}
}

func (f *fakeEvdev) record(ctx context.Context, op operation) error {
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > time.Second {
		f.t.Errorf("unbounded %v: deadline %v", op, deadline)
	}
	f.calls = append(f.calls, op)
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.hook != nil {
		return f.hook(ctx, op)
	}
	return nil
}

func (f *fakeEvdev) Read(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode) (inputplan.KeyCode, error) {
	if err := f.record(ctx, operation{"read", id, 0}); err != nil {
		return 0, err
	}
	code, ok := f.table[id][scan]
	if !ok {
		return 0, fault
	}
	return code, nil
}

func (f *fakeEvdev) Check(ctx context.Context, id inputplan.InterfaceID, _ inputplan.ScanCode, code inputplan.KeyCode) error {
	return f.record(ctx, operation{"check", id, code})
}

func (f *fakeEvdev) Write(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode, code inputplan.KeyCode) error {
	if err := f.record(ctx, operation{"write", id, code}); err != nil {
		return err
	}
	f.table[id][scan] = code
	return nil
}

func (f *fakeEvdev) assertCodes(first, second inputplan.KeyCode) {
	f.t.Helper()
	got := [2]inputplan.KeyCode{f.table[main][caps], f.table[secondary][caps]}
	if got != [2]inputplan.KeyCode{first, second} {
		f.t.Fatalf("Caps Lock mappings = %v; want [%d %d]", got, first, second)
	}
	if f.table[main][other] != inputplan.KeyF5 || f.table[secondary][other] != inputplan.KeyF5 {
		f.t.Fatal("remap touched unrelated scancodes")
	}
}

func (f *fakeEvdev) assertWrites(want ...operation) {
	f.t.Helper()
	var got []operation
	for _, call := range f.calls {
		if call.kind == "write" {
			got = append(got, call)
		}
	}
	if !slices.Equal(got, want) {
		f.t.Fatalf("writes = %v; want %v", got, want)
	}
}

func apply(t *testing.T, engine *remap.Engine) inputplan.RemapPlan {
	t.Helper()
	plan, err := engine.Apply(t.Context(), interfaces, caps, inputplan.KeyF5)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestApplyUndo(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	plan := apply(t, engine)
	wantPlan, err := inputplan.DemoRemap(false)
	if err != nil {
		t.Fatal(err)
	}
	wantPlan.Changes[0].Interface, wantPlan.Changes[1].Interface = main, secondary
	if plan != wantPlan {
		t.Fatalf("plan = %+v; want %+v", plan, wantPlan)
	}
	want := []operation{
		{"read", main, 0}, {"read", secondary, 0},
		{"check", main, inputplan.KeyF5}, {"check", secondary, inputplan.KeyF5},
		{"read", main, 0}, {"write", main, inputplan.KeyF5}, {"read", main, 0},
		{"read", secondary, 0}, {"write", secondary, inputplan.KeyF5}, {"read", secondary, 0},
		{"read", main, 0}, {"read", secondary, 0},
	}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("apply calls = %v; want %v", f.calls, want)
	}
	f.assertCodes(inputplan.KeyF5, inputplan.KeyF5)
	if _, err := engine.Apply(t.Context(), interfaces, caps, inputplan.KeyF5); !errors.Is(err, remap.ErrActive) {
		t.Fatalf("second apply: %v", err)
	}
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
	want = append(want,
		operation{"read", secondary, 0}, operation{"write", secondary, inputplan.KeyCapsLock}, operation{"read", secondary, 0},
		operation{"read", main, 0}, operation{"write", main, inputplan.KeyCapsLock}, operation{"read", main, 0})
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("apply/undo calls = %v; want %v", f.calls, want)
	}
}

func TestCancelledUndoReportsPendingRestoration(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	apply(t, engine)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := engine.Undo(ctx)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, remap.ErrRestoreUnverified) {
		t.Fatalf("undo = %v; want cancelled with restoration still pending", err)
	}
	f.assertCodes(inputplan.KeyF5, inputplan.KeyF5)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5})
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
}

func TestUndoPreservesDistinctBaselines(t *testing.T) {
	f := keyboard(t)
	f.table[main][caps] = inputplan.KeyF5 // Already at target: never owned.
	f.table[secondary][caps] = third
	engine := remap.New(f)
	apply(t, engine)
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(inputplan.KeyF5, third)
	f.assertWrites(operation{"write", secondary, inputplan.KeyF5}, operation{"write", secondary, third})
}

func TestPreflightRefusesWithoutWrites(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ids    [2]inputplan.InterfaceID
		target inputplan.KeyCode
		setup  func(*fakeEvdev)
	}{
		{"duplicate identity", [2]inputplan.InterfaceID{main, main}, inputplan.KeyF5, nil},
		{"blank identity", [2]inputplan.InterfaceID{main, " "}, inputplan.KeyF5, nil},
		{"missing interface", [2]inputplan.InterfaceID{main, "absent"}, inputplan.KeyF5, nil},
		{"missing mapping", interfaces, inputplan.KeyF5, func(f *fakeEvdev) { delete(f.table[secondary], caps) }},
		{"unsupported original", interfaces, inputplan.KeyF5, func(f *fakeEvdev) { f.table[secondary][caps] = 0 }},
		{"unsupported target", interfaces, 115, nil},
		{"uncertain capability", interfaces, inputplan.KeyF5, func(f *fakeEvdev) {
			f.hook = func(_ context.Context, op operation) error {
				if op.kind == "check" && op.id == secondary {
					return fault
				}
				return nil
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := keyboard(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			plan, err := remap.New(f).Apply(t.Context(), tc.ids, caps, tc.target)
			if err == nil || plan != (inputplan.RemapPlan{}) {
				t.Fatalf("plan = %+v, error = %v; want validation failure and empty plan", plan, err)
			}
			f.assertWrites()
		})
	}
}

func TestApplyRollsBackOnWriteFailure(t *testing.T) {
	for _, landed := range []bool{false, true} {
		name := "not applied"
		if landed {
			name = "applied despite error"
		}
		t.Run(name, func(t *testing.T) {
			f := keyboard(t)
			f.hook = func(_ context.Context, op operation) error {
				if op != (operation{"write", secondary, inputplan.KeyF5}) {
					return nil
				}
				if landed {
					f.table[secondary][caps] = inputplan.KeyF5
				}
				return fault
			}
			engine := remap.New(f)
			_, err := engine.Apply(t.Context(), interfaces, caps, inputplan.KeyF5)
			if !errors.Is(err, fault) || errors.Is(err, remap.ErrRestoreUnverified) {
				t.Fatalf("apply: %v; want write error with verified rollback", err)
			}
			f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
			want := []operation{{"write", main, inputplan.KeyF5}, {"write", secondary, inputplan.KeyF5}}
			if landed {
				want = append(want, operation{"write", secondary, inputplan.KeyCapsLock})
			}
			f.assertWrites(append(want, operation{"write", main, inputplan.KeyCapsLock})...)
		})
	}
}

func TestApplyRollsBackAfterCancellation(t *testing.T) {
	f := keyboard(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.hook = func(_ context.Context, op operation) error {
		if op == (operation{"write", main, inputplan.KeyF5}) {
			cancel() // The caller cancels while a write is in flight.
		}
		return nil
	}
	_, err := remap.New(f).Apply(ctx, interfaces, caps, inputplan.KeyF5)
	if !errors.Is(err, context.Canceled) || errors.Is(err, remap.ErrRestoreUnverified) {
		t.Fatalf("apply: %v; want cancellation with verified rollback", err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", main, inputplan.KeyCapsLock})
}

func TestApplyRollsBackWhenConfirmationFails(t *testing.T) {
	f := keyboard(t)
	var reads int
	f.hook = func(_ context.Context, op operation) error {
		if op != (operation{"read", secondary, 0}) {
			return nil
		}
		reads++
		if reads == 3 {
			return fault
		}
		return nil
	}
	_, err := remap.New(f).Apply(t.Context(), interfaces, caps, inputplan.KeyF5)
	if !errors.Is(err, fault) || !errors.Is(err, remap.ErrUnconfirmed) || errors.Is(err, remap.ErrRestoreUnverified) {
		t.Fatalf("apply: %v; want failed confirmation with verified rollback", err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5},
		operation{"write", secondary, inputplan.KeyCapsLock}, operation{"write", main, inputplan.KeyCapsLock})
}

func TestFinalConfirmationPreservesConcurrentChange(t *testing.T) {
	f := keyboard(t)
	f.hook = func(_ context.Context, op operation) error {
		if op == (operation{"write", secondary, inputplan.KeyF5}) {
			f.table[main][caps] = third
		}
		return nil
	}
	engine := remap.New(f)
	if _, err := engine.Apply(t.Context(), interfaces, caps, inputplan.KeyF5); !errors.Is(err, remap.ErrConflict) {
		t.Fatalf("apply: %v; want conflict", err)
	}
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(third, inputplan.KeyCapsLock)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5},
		operation{"write", secondary, inputplan.KeyCapsLock})
}

func TestApplyConflictsDoNotOverwriteThirdParty(t *testing.T) {
	for _, afterWrite := range []bool{false, true} {
		name := "before write"
		if afterWrite {
			name = "at confirmation"
		}
		t.Run(name, func(t *testing.T) {
			f := keyboard(t)
			trigger := 2 // The second read is just before writing secondary.
			if afterWrite {
				trigger = 3
			}
			var reads int
			f.hook = func(_ context.Context, op operation) error {
				if op != (operation{"read", secondary, 0}) {
					return nil
				}
				reads++
				if reads == trigger {
					f.table[secondary][caps] = third
				}
				return nil
			}
			_, err := remap.New(f).Apply(t.Context(), interfaces, caps, inputplan.KeyF5)
			if !errors.Is(err, remap.ErrConflict) {
				t.Fatalf("apply: %v; want conflict", err)
			}
			f.assertCodes(inputplan.KeyCapsLock, third)
			want := []operation{{"write", main, inputplan.KeyF5}}
			if afterWrite {
				want = append(want, operation{"write", secondary, inputplan.KeyF5})
			}
			f.assertWrites(append(want, operation{"write", main, inputplan.KeyCapsLock})...)
		})
	}
}

func TestUndoDoesNotReclaimDivergedMapping(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	apply(t, engine)
	f.table[secondary][caps] = third
	if err := engine.Undo(t.Context()); !errors.Is(err, remap.ErrConflict) {
		t.Fatalf("undo: %v; want conflict", err)
	}
	f.assertCodes(inputplan.KeyCapsLock, third)
	f.table[secondary][caps] = inputplan.KeyF5
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyF5)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5},
		operation{"write", main, inputplan.KeyCapsLock})
}

func TestRestoreUnverifiedDoesNotBlockOtherInterface(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	apply(t, engine)
	f.hook = func(ctx context.Context, op operation) error {
		if op == (operation{"read", secondary, 0}) {
			<-ctx.Done() // Simulate an unresponsive interface.
			return ctx.Err()
		}
		return nil
	}
	err := engine.Undo(t.Context())
	if !errors.Is(err, remap.ErrRestoreUnverified) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("undo: %v; want unverified restoration caused by timeout", err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyF5)
	f.hook = nil
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
}

func TestUndoDoesNotFollowReplacementInterface(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	apply(t, engine)
	const replacement inputplan.InterfaceID = "secondary-new-instance"
	f.table[replacement] = map[inputplan.ScanCode]inputplan.KeyCode{caps: inputplan.KeyF5}
	delete(f.table, secondary)
	if err := engine.Undo(t.Context()); !errors.Is(err, remap.ErrRestoreUnverified) {
		t.Fatalf("undo: %v; want unverified restoration for disconnected interface", err)
	}
	if f.table[main][caps] != inputplan.KeyCapsLock || f.table[replacement][caps] != inputplan.KeyF5 {
		t.Fatalf("unexpected mappings after replacement: %v", f.table)
	}
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5},
		operation{"write", main, inputplan.KeyCapsLock})
}

func TestUnconfirmedRestoreIsNotSilentlyRetried(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	apply(t, engine)
	f.hook = func(_ context.Context, op operation) error {
		if op == (operation{"write", secondary, inputplan.KeyCapsLock}) {
			return fault
		}
		return nil
	}
	if err := engine.Undo(t.Context()); !errors.Is(err, remap.ErrRestoreUnverified) || !errors.Is(err, fault) {
		t.Fatalf("undo: %v; want unverified restoration and write error", err)
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyF5)
	f.assertWrites(operation{"write", main, inputplan.KeyF5}, operation{"write", secondary, inputplan.KeyF5},
		operation{"write", secondary, inputplan.KeyCapsLock}, operation{"write", main, inputplan.KeyCapsLock})
}

func TestRemapOperationsCannotOverlap(t *testing.T) {
	f := keyboard(t)
	engine := remap.New(f)
	started, release := make(chan struct{}), make(chan struct{})
	f.hook = func(ctx context.Context, op operation) error {
		if op != (operation{"check", main, inputplan.KeyF5}) {
			return nil
		}
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := engine.Apply(t.Context(), interfaces, caps, inputplan.KeyF5)
		done <- err
	}()
	<-started
	err := engine.Undo(t.Context())
	close(release)
	if !errors.Is(err, remap.ErrBusy) {
		t.Fatalf("overlapping undo: %v; want busy", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
