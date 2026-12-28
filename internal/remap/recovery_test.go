package remap_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

func TestApplyJournaledPublishesBeforeWritingAndBlocksAnotherAttempt(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "recovery.json")
	const instance evdevjournal.InstanceID = "verified-fixture"
	f := keyboard(t)
	f.hook = func(_ context.Context, op operation) error {
		if op.kind != "write" {
			return nil
		}
		entry, err := evdevjournal.Load(path)
		if err != nil || entry.Instance != instance || entry.Plan.Changes[0].Before != inputplan.KeyCapsLock ||
			entry.Plan.Changes[1].Before != inputplan.KeyCapsLock {
			t.Fatalf("write reached transport without the original recovery journal: %v", err)
		}
		return nil
	}
	record := func(plan inputplan.RemapPlan) error { return evdevjournal.Create(path, instance, plan) }
	engine := remap.New(f)
	if _, err := engine.ApplyJournaled(t.Context(), interfaces, caps, inputplan.KeyF5, record); err != nil {
		t.Fatal(err)
	}
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	// A fresh process may not stage a new attempt until a human has dealt with
	// the existing journal, even when the table currently looks unchanged.
	fresh := remap.New(f)
	if _, err := fresh.ApplyJournaled(t.Context(), interfaces, caps, inputplan.KeyF5, record); !errors.Is(err, evdevjournal.ErrUnresolved) {
		t.Fatalf("apply with unresolved journal = %v", err)
	}
	f.assertWrites()
}

func TestInspectRecoveryWithoutWriting(t *testing.T) {
	plan, err := inputplan.DemoRemap(false)
	if err != nil {
		t.Fatal(err)
	}
	plan.Changes[0].Interface, plan.Changes[1].Interface = main, secondary
	for _, tt := range []struct {
		name   string
		first  inputplan.KeyCode
		second inputplan.KeyCode
		want   remap.RecoveryState
		err    error
	}{
		{"already restored", inputplan.KeyCapsLock, inputplan.KeyCapsLock, remap.RecoveryAlreadyRestored, nil},
		{"crash after first write", inputplan.KeyF5, inputplan.KeyCapsLock, remap.RecoveryRequiresConfirmation, nil},
		{"crash after both writes", inputplan.KeyF5, inputplan.KeyF5, remap.RecoveryRequiresConfirmation, nil},
		{"third-party value on second node", inputplan.KeyF5, third, remap.RecoveryUnverified, remap.ErrConflict},
		{"second node unavailable", inputplan.KeyF5, 0, remap.RecoveryUnverified, remap.ErrRestoreUnverified},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := keyboard(t)
			f.table[main][caps], f.table[secondary][caps] = tt.first, tt.second
			if tt.second == 0 {
				delete(f.table[secondary], caps)
			}
			fresh := remap.New(f)
			got, err := fresh.InspectRecovery(t.Context(), plan)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("recovery inspection = (%v, %v); want (%v, %v)", got, err, tt.want, tt.err)
			}
			if err := fresh.Undo(t.Context()); err != nil {
				t.Fatal(err)
			}
			f.assertWrites()
		})
	}
}

func TestExplicitRecoveryAfterPartialWrite(t *testing.T) {
	plan, err := inputplan.DemoRemap(false)
	if err != nil {
		t.Fatal(err)
	}
	plan.Changes[0].Interface, plan.Changes[1].Interface = main, secondary
	f := keyboard(t)
	f.table[main][caps] = inputplan.KeyF5
	engine := remap.New(f)
	if err := engine.RestoreRecovery(t.Context(), plan, 0); !errors.Is(err, remap.ErrRecoveryConsent) || len(f.calls) != 0 {
		t.Fatalf("without confirmation: %v; transport calls = %v", err, f.calls)
	}
	for range 2 {
		if err := engine.RestoreRecovery(t.Context(), plan, remap.ConfirmRecovery); err != nil {
			t.Fatal(err)
		}
	}
	f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyCapsLock)
	f.assertWrites(operation{"write", main, inputplan.KeyCapsLock})
}

func TestExplicitRecoveryStopsBeforeOrDuringWrites(t *testing.T) {
	plan, err := inputplan.DemoRemap(false)
	if err != nil {
		t.Fatal(err)
	}
	plan.Changes[0].Interface, plan.Changes[1].Interface = main, secondary
	t.Run("preflight conflict on second node", func(t *testing.T) {
		f := keyboard(t)
		f.table[main][caps], f.table[secondary][caps] = inputplan.KeyF5, third
		err := remap.New(f).RestoreRecovery(t.Context(), plan, remap.ConfirmRecovery)
		if !errors.Is(err, remap.ErrConflict) {
			t.Fatalf("recovery error = %v; want conflict", err)
		}
		f.assertWrites()
		f.assertCodes(inputplan.KeyF5, third)
	})
	t.Run("first write fails after landing", func(t *testing.T) {
		f := keyboard(t)
		f.table[main][caps], f.table[secondary][caps] = inputplan.KeyF5, inputplan.KeyF5
		f.hook = func(_ context.Context, op operation) error {
			if op == (operation{"write", main, inputplan.KeyCapsLock}) {
				f.table[main][caps] = inputplan.KeyCapsLock
				return fault
			}
			return nil
		}
		err := remap.New(f).RestoreRecovery(t.Context(), plan, remap.ConfirmRecovery)
		if !errors.Is(err, remap.ErrRestoreUnverified) || !errors.Is(err, fault) {
			t.Fatalf("recovery error = %v; want incomplete restoration", err)
		}
		f.assertWrites(operation{"write", main, inputplan.KeyCapsLock})
		f.assertCodes(inputplan.KeyCapsLock, inputplan.KeyF5)
	})
}
