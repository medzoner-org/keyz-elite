package evdevremap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

func newTransaction(t *testing.T, f *fixture) remapTransaction {
	t.Helper()
	if err := f.tr.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return remapTransaction{kernel: f.k, sysRoot: f.sysRoot, devRoot: f.devRoot, journalPath: filepath.Join(dir, "recovery.json"), bootID: fixtureBoot}
}

func TestRestoreRefusesMissingOrInvalidJournalBeforeOpeningEvdev(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	f.k.onOpen = func(path string) { t.Fatalf("restore opened %s without a valid journal", path) }
	if err := tx.restore(t.Context(), remap.ConfirmRecovery); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore without journal: %v", err)
	}
	if err := os.WriteFile(tx.journalPath, []byte("invalid journal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := tx.restore(t.Context(), remap.ConfirmRecovery); !errors.Is(err, evdevjournal.ErrInvalid) {
		t.Fatalf("restore with corrupt journal: %v", err)
	}
}

func TestPreviewRestoresPairOnCancellationAndNeverOpensOtherKeyboard(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	foreign := t.TempDir()
	usbHost(t, foreign, "1234", "5678")
	inputDevice(t, foreign, keyBitmap)
	evNode(t, f.sysRoot, "event99", foreign)
	f.k.table["event99"] = inputplan.KeyCapsLock
	f.k.onOpen = func(path string) {
		if filepath.Base(path) == "event99" {
			t.Fatal("preview opened the other keyboard")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := tx.preview(ctx, func(context.Context) error {
		for _, id := range f.ids() {
			if f.k.table[string(id)] != inputplan.KeyF5 {
				t.Fatalf("observation started before %s was remapped", id)
			}
		}
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("preview = %v; want cancellation after rollback", err)
	}
	ids := f.ids()
	for _, id := range append(ids[:], "event99") {
		if f.k.table[string(id)] != inputplan.KeyCapsLock {
			t.Fatalf("%s not at baseline after preview", id)
		}
	}
}

// Characterize the blocker in ADR 0003, not a safe rollback. The physical
// F5 keeps its capability, so changing the table need not release F5.
func TestRestoredTableCanLeaveF5Down(t *testing.T) {
	runRollbackCases(t, false)
}

func TestDeviceLatchPreservesF5Release(t *testing.T) {
	runRollbackCases(t, true)
}

func runRollbackCases(t *testing.T, latch bool) {
	t.Helper()
	for _, path := range []string{"expiry", "cancel", "recovery"} {
		for _, timing := range []string{"held", "before-write"} {
			t.Run(fmt.Sprintf("%s/%s", path, timing), func(t *testing.T) {
				checkHeldKeyRollback(t, path, timing == "held", latch)
			})
		}
	}
}

func checkHeldKeyRollback(t *testing.T, path string, held, latch bool) {
	t.Helper()
	f := openFixture(t)
	tx := newTransaction(t, f)
	node := string(f.ids()[0])
	if latch {
		f.k.heldCaps = make(map[string]inputplan.KeyCode)
	}
	var pressed inputplan.KeyCode
	press := func() {
		pressed = f.k.pressCaps(node)
	}
	pressWhileActive := func() {
		if held {
			press()
		}
	}
	// After the last read, just before the fake kernel changes the mapping.
	beforeWrite := func(name string, code inputplan.KeyCode) {
		if !held && name == node && code == inputplan.KeyCapsLock {
			press()
		}
	}
	switch path {
	case "recovery":
		interruptBeforeSecondWrite(t, tx, f, pressWhileActive)
		f.k.onSet = beforeWrite
		if err := tx.restore(t.Context(), remap.ConfirmRecovery); err != nil {
			t.Fatal(err)
		}
	case "expiry", "cancel":
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		err := tx.preview(ctx, func(context.Context) error {
			pressWhileActive()
			f.k.onSet = beforeWrite
			if path == "cancel" {
				cancel()
			}
			return nil // normal observation window elapsed
		})
		if !errors.Is(err, ctx.Err()) {
			t.Fatalf("preview: %v, want %v", err, ctx.Err())
		}
	}
	entry, err := evdevjournal.Load(tx.journalPath)
	if err != nil {
		t.Fatal(err)
	}
	state, err := inspectRecovery(t.Context(), f.k, f.sysRoot, f.devRoot, tx.bootID, entry)
	if err != nil || state != remap.RecoveryAlreadyRestored {
		t.Fatalf("inspection: %v, %v", state, err)
	}
	if pressed != inputplan.KeyF5 {
		t.Fatalf("press = %d, want F5", pressed)
	}
	want := inputplan.KeyCapsLock // unmatched F5 in the current evdev model
	if latch {
		want = pressed
		other := string(f.ids()[1])
		if key, up := f.k.pressCaps(other), f.k.releaseCaps(other); key != inputplan.KeyCapsLock || up != key {
			t.Fatalf("other node press/release = %d/%d, want Caps Lock", key, up)
		}
		if repeat := f.k.pressCaps(node); repeat != pressed {
			t.Fatalf("repeat = %d, want F5", repeat)
		}
	}
	if release := f.k.releaseCaps(node); release != want {
		t.Fatalf("release = %d, want %d", release, want)
	}
	if next, release := f.k.pressCaps(node), f.k.releaseCaps(node); next != inputplan.KeyCapsLock || release != next {
		t.Fatalf("next press/release = %d/%d, want Caps Lock", next, release)
	}
}

func interruptBeforeSecondWrite(t *testing.T, tx remapTransaction, f *fixture, beforeStop func()) {
	t.Helper()
	dir := filepath.Dir(tx.journalPath)
	interrupted := errors.New("simulated stop before second write")
	f.k.onSet = func(name string, _ inputplan.KeyCode) {
		other, err := evdevjournal.Acquire(dir)
		if other != nil {
			_ = other.Close()
		}
		if !errors.Is(err, evdevjournal.ErrBusy) {
			t.Fatalf("lease not held during the ioctl: %v", err)
		}
		if _, err := evdevjournal.Load(tx.journalPath); err != nil {
			t.Fatalf("journal not available during the ioctl: %v", err)
		}
		if name == string(f.ids()[1]) {
			if beforeStop != nil {
				beforeStop()
			}
			panic(interrupted)
		}
	}
	defer func() {
		if got := recover(); got != interrupted {
			t.Fatalf("interruption = %v; want simulated stop", got)
		}
	}()
	_ = tx.applyAndUndo(t.Context())
}

func TestLockedRemapRecoveryAfterInterruption(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	dir := filepath.Dir(tx.journalPath)
	lease, err := evdevjournal.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	f.k.clearRequests()
	if err := tx.applyAndUndo(t.Context()); !errors.Is(err, evdevjournal.ErrBusy) || len(f.k.requests()) != 0 {
		t.Fatalf("contended apply reached evdev: %v", err)
	}
	if err := tx.restore(t.Context(), remap.ConfirmRecovery); !errors.Is(err, evdevjournal.ErrBusy) || len(f.k.requests()) != 0 {
		t.Fatalf("contended restore reached evdev: %v", err)
	}
	if err := tx.closeRestored(t.Context()); !errors.Is(err, evdevjournal.ErrBusy) || len(f.k.requests()) != 0 {
		t.Fatalf("contended close reached evdev: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	ids := f.ids()
	interruptBeforeSecondWrite(t, tx, f, nil)
	if f.k.openFiles() != 0 || f.k.table[string(ids[0])] != inputplan.KeyF5 || f.k.table[string(ids[1])] != inputplan.KeyCapsLock {
		t.Fatal("interruption did not leave exactly one changed node and close both descriptors")
	}
	before, err := evdevjournal.Load(tx.journalPath)
	if err != nil {
		t.Fatal(err)
	}
	f.k.clearRequests()
	if err := tx.restore(t.Context(), 0); !errors.Is(err, remap.ErrRecoveryConsent) || len(f.k.requests()) != 0 {
		t.Fatalf("unconfirmed recovery reached evdev: %v", err)
	}
	wrongBoot := tx
	wrongBoot.bootID = "82b15506-caf0-4e36-ab53-4f5cc0423f28"
	if err := wrongBoot.restore(t.Context(), remap.ConfirmRecovery); !errors.Is(err, ErrInstance) || slices.Contains(f.k.requests(), evioCSKeyCodeV2) {
		t.Fatalf("recovery for a different boot = %v", err)
	}
	if err := wrongBoot.closeRestored(t.Context()); !errors.Is(err, ErrInstance) {
		t.Fatalf("close for a different boot: %v", err)
	}
	if err := tx.closeRestored(t.Context()); !errors.Is(err, remap.ErrRestoreUnverified) || slices.Contains(f.k.requests(), evioCSKeyCodeV2) {
		t.Fatalf("close before recovery: %v", err)
	}
	inputDevice(t, f.tr.nodes[0].instance, "8000000000000000")
	if err := tx.restore(t.Context(), remap.ConfirmRecovery); err != nil {
		t.Fatal(err)
	}
	inputDevice(t, f.tr.nodes[0].instance, keyBitmap)
	f.k.onSet = nil
	state, err := inspectRecovery(t.Context(), f.k, f.sysRoot, f.devRoot, tx.bootID, before)
	if err != nil || state != remap.RecoveryAlreadyRestored {
		t.Fatalf("post-recovery status = %v, %v", state, err)
	}
	if after, err := evdevjournal.Load(tx.journalPath); err != nil || after != before {
		t.Fatalf("journal was not retained: %v", err)
	}
	f.k.clearRequests()
	if err := tx.applyAndUndo(t.Context()); !errors.Is(err, evdevjournal.ErrUnresolved) || slices.Contains(f.k.requests(), evioCSKeyCodeV2) {
		t.Fatalf("new attempt with unresolved journal = %v", err)
	}
	f.k.clearRequests()
	if err := tx.closeRestored(t.Context()); err != nil || slices.Contains(f.k.requests(), evioCSKeyCodeV2) || f.k.openFiles() != 0 {
		t.Fatalf("close did not use read-only inspection: %v", err)
	}
	if _, err := evdevjournal.Load(tx.journalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified journal not finalized: %v", err)
	}
	f.k.clearRequests()
	if err := tx.closeRestored(t.Context()); !errors.Is(err, os.ErrNotExist) || len(f.k.requests()) != 0 {
		t.Fatalf("missing journal reached evdev: %v", err)
	}
	if err := tx.applyAndUndo(t.Context()); err != nil {
		t.Fatalf("verified close should permit a new attempt: %v", err)
	}
}

func TestApplyRefusesUnverifiedPreflight(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*testing.T, *fixture)
		want error
	}{
		{
			name: "second interface lacks F5 capability",
			edit: func(t *testing.T, f *fixture) {
				const capsLockOnlyBitmap = "400000000000000"
				inputDevice(t, f.tr.nodes[1].instance, capsLockOnlyBitmap)
			},
			want: ErrPair,
		},
		{
			name: "second interface already maps to F5",
			edit: func(_ *testing.T, f *fixture) {
				f.k.table[f.tr.nodes[1].name] = inputplan.KeyF5
			},
			want: evdevjournal.ErrInvalid,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := openFixture(t)
			tx := newTransaction(t, f)
			tc.edit(t, f)
			f.k.clearRequests()
			if err := tx.applyAndUndo(t.Context()); !errors.Is(err, tc.want) {
				t.Fatalf("apply = %v; want %v", err, tc.want)
			}
			if slices.Contains(f.k.requests(), evioCSKeyCodeV2) || f.k.openFiles() != 0 {
				t.Fatal("refusal wrote a keycode or leaked a descriptor")
			}
			if _, err := evdevjournal.Load(tx.journalPath); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("refusal unexpectedly published a journal: %v", err)
			}
		})
	}
}

func TestCancelledApplyRestoresFirstInterfaceAndKeepsJournal(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type write struct {
		node string
		code inputplan.KeyCode
	}
	var writes []write
	f.k.onSet = func(name string, code inputplan.KeyCode) {
		writes = append(writes, write{node: name, code: code})
		if code == inputplan.KeyF5 {
			cancel()
		}
	}
	if err := tx.applyAndUndo(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled apply = %v; want cancellation", err)
	}
	first := f.tr.nodes[0].name
	want := []write{{node: first, code: inputplan.KeyF5}, {node: first, code: inputplan.KeyCapsLock}}
	if !slices.Equal(writes, want) {
		t.Fatalf("writes = %v; want only %v", writes, want)
	}
	entry, err := evdevjournal.Load(tx.journalPath)
	if err != nil {
		t.Fatalf("cancellation lost the journal: %v", err)
	}
	if state, err := inspectRecovery(t.Context(), f.k, f.sysRoot, f.devRoot, fixtureBoot, entry); err != nil || state != remap.RecoveryAlreadyRestored {
		t.Fatalf("post-cancellation status = %v, %v; want restored", state, err)
	}
	if err := tx.closeRestored(t.Context()); err != nil {
		t.Fatalf("close after confirmed rollback: %v", err)
	}
	if !slices.Equal(writes, want) || f.k.openFiles() != 0 {
		t.Fatal("inspection or closing wrote a keycode or leaked a descriptor")
	}
	if _, err := evdevjournal.Load(tx.journalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal remains after verified closure: %v", err)
	}
}

func TestCloseRequiresFreshProofUnderLease(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*testing.T, *fixture, context.CancelFunc)
		want error
	}{
		{
			name: "second mapping changed since read-only status",
			edit: func(_ *testing.T, f *fixture, _ context.CancelFunc) {
				f.k.table[f.tr.nodes[1].name] = inputplan.KeyF5
			},
			want: remap.ErrRestoreUnverified,
		},
		{
			name: "second mapping is a third-party value",
			edit: func(_ *testing.T, f *fixture, _ context.CancelFunc) {
				f.k.table[f.tr.nodes[1].name] = 64
			},
			want: remap.ErrConflict,
		},
		{
			name: "second mapping is unreadable",
			edit: func(_ *testing.T, f *fixture, _ context.CancelFunc) {
				delete(f.k.table, f.tr.nodes[1].name)
			},
			want: ErrDisconnected,
		},
		{
			name: "second mapping cannot be narrowed to the baseline",
			edit: func(_ *testing.T, f *fixture, _ context.CancelFunc) {
				f.k.rawKeycode = func(name string, code uint32) uint32 {
					if name == f.tr.nodes[1].name {
						return code | 1<<16
					}
					return code
				}
			},
			want: ErrScope,
		},
		{
			name: "first node recycled while reading the second",
			edit: func(t *testing.T, f *fixture, _ context.CancelFunc) {
				f.k.rawKeycode = func(name string, code uint32) uint32 {
					if name != f.tr.nodes[1].name {
						return code
					}
					path := f.tr.nodes[0].instance
					if err := os.Rename(path, path+"-previous"); err != nil {
						t.Fatal(err)
					}
					inputDevice(t, path, keyBitmap)
					return code
				}
			},
			want: ErrInstance,
		},
		{
			name: "inspection cancelled during read",
			edit: func(_ *testing.T, f *fixture, cancel context.CancelFunc) {
				f.k.onGet = cancel
			},
			want: context.Canceled,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := openFixture(t)
			tx := newTransaction(t, f)
			if err := tx.applyAndUndo(t.Context()); err != nil {
				t.Fatal(err)
			}
			before, err := evdevjournal.Load(tx.journalPath)
			if err != nil {
				t.Fatal(err)
			}
			if state, err := inspectRecovery(t.Context(), f.k, f.sysRoot, f.devRoot, fixtureBoot, before); err != nil || state != remap.RecoveryAlreadyRestored {
				t.Fatalf("initial status = %v, %v; want restored", state, err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tc.edit(t, f, cancel)
			f.k.clearRequests()
			f.k.access = nil
			onGet := f.k.onGet
			f.k.onGet = func() {
				dir := filepath.Dir(tx.journalPath)
				other, err := evdevjournal.Acquire(dir)
				if other != nil {
					_ = other.Close()
				}
				if !errors.Is(err, evdevjournal.ErrBusy) {
					t.Fatalf("closure read without exclusive lease: %v", err)
				}
				if onGet != nil {
					onGet()
				}
			}
			if err := tx.closeRestored(ctx); !errors.Is(err, tc.want) {
				t.Fatalf("close = %v; want %v", err, tc.want)
			}
			if !slices.Equal(f.k.access, []nodeAccess{inspectionOnly, inspectionOnly}) ||
				slices.Contains(f.k.requests(), evioCSKeyCodeV2) || f.k.openFiles() != 0 {
				t.Fatal("closure used writable access, issued a SET, or leaked a descriptor")
			}
			if after, err := evdevjournal.Load(tx.journalPath); err != nil || after != before {
				t.Fatalf("refused closure lost or changed the journal: %v", err)
			}
		})
	}
}

func TestConfirmedRecoveryChecksSecondInterfaceBeforeWritingFirst(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	if err := tx.applyAndUndo(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := evdevjournal.Load(tx.journalPath)
	if err != nil {
		t.Fatal(err)
	}
	first, second := f.tr.nodes[0].name, f.tr.nodes[1].name
	f.k.table[first], f.k.table[second] = inputplan.KeyF5, 64
	f.k.clearRequests()
	if err := tx.restore(t.Context(), remap.ConfirmRecovery); !errors.Is(err, remap.ErrConflict) {
		t.Fatalf("confirmed restore = %v; want conflict", err)
	}
	if slices.Contains(f.k.requests(), evioCSKeyCodeV2) || f.k.openFiles() != 0 ||
		f.k.table[first] != inputplan.KeyF5 || f.k.table[second] != 64 {
		t.Fatal("restore wrote despite a conflict or leaked a descriptor")
	}
	if after, err := evdevjournal.Load(tx.journalPath); err != nil || after != before {
		t.Fatalf("refused restoration lost or changed the journal: %v", err)
	}
}

func TestRemapPublishesInLeasedDirectoryAfterRename(t *testing.T) {
	f := openFixture(t)
	if err := f.tr.Close(); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	dir, moved := filepath.Join(parent, "state"), filepath.Join(parent, "moved")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const name = "recovery.json"
	tx := remapTransaction{kernel: f.k, sysRoot: f.sysRoot, devRoot: f.devRoot, journalPath: filepath.Join(dir, name), bootID: fixtureBoot}
	f.k.onGet = func() {
		f.k.onGet = nil
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.applyAndUndo(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := evdevjournal.Load(filepath.Join(moved, name)); err != nil {
		t.Fatalf("leased directory lost its journal: %v", err)
	}
	if _, err := evdevjournal.Load(tx.journalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory was used: %v", err)
	}
}
