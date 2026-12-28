package evdevremap

import (
	"errors"
	"os"
	"slices"
	"testing"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

const fixtureBoot = "82b15506-caf0-4e36-ab53-4f5cc0423f27"

func TestRecoveryOnReopenedPairNeverWrites(t *testing.T) {
	for _, tc := range []struct {
		name    string
		boot    string
		replace bool
		wrongID bool
		current inputplan.KeyCode
		want    remap.RecoveryState
		err     error
	}{
		{name: "first write landed", boot: fixtureBoot, current: inputplan.KeyF5, want: remap.RecoveryRequiresConfirmation},
		{name: "baseline intact", boot: fixtureBoot, current: inputplan.KeyCapsLock, want: remap.RecoveryAlreadyRestored},
		{name: "third party value", boot: fixtureBoot, current: 64, err: remap.ErrConflict},
		{name: "different boot", boot: "82b15506-caf0-4e36-ab53-4f5cc0423f28", err: ErrInstance},
		{name: "recycled node", boot: fixtureBoot, replace: true, err: ErrInstance},
		{name: "foreign journal interface", boot: fixtureBoot, wrongID: true, err: ErrInstance},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := openFixture(t)
			instance, err := f.tr.recoveryIdentity(fixtureBoot)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := inputplan.DemoRemap(false)
			if err != nil {
				t.Fatal(err)
			}
			ids := f.ids()
			plan.Changes[0].Interface, plan.Changes[1].Interface = ids[0], ids[1]
			if tc.wrongID {
				plan.Changes[1].Interface = "event99"
			}
			if err := f.tr.Close(); err != nil {
				t.Fatal(err)
			}
			if tc.replace {
				path := f.tr.nodes[0].instance
				if err := os.Rename(path, path+"-previous"); err != nil {
					t.Fatal(err)
				}
				inputDevice(t, path, keyBitmap)
			}
			if tc.current != 0 {
				f.k.table[string(ids[0])] = tc.current
			}
			if tc.current == inputplan.KeyF5 {
				inputDevice(t, f.tr.nodes[0].instance, "8000000000000000")
				if _, err := preflightNodes(t.Context(), f.sysRoot); !errors.Is(err, ErrPair) {
					t.Fatalf("ordinary preflight must still require Caps Lock: %v", err)
				}
			}
			f.k.clearRequests()
			f.k.access = nil
			state, err := inspectRecovery(t.Context(), f.k, f.sysRoot, f.devRoot, tc.boot, evdevjournal.Entry{Instance: instance, Plan: plan})
			if state != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("inspection = (%v, %v); want (%v, %v)", state, err, tc.want, tc.err)
			}
			wantAccess := []nodeAccess{inspectionOnly, inspectionOnly}
			if errors.Is(tc.err, ErrInstance) {
				wantAccess = nil
			}
			if !slices.Equal(f.k.access, wantAccess) || f.k.openFiles() != 0 {
				t.Fatal("inspection used writable or leaked descriptors")
			}
			requests := f.k.requests()
			if slices.Contains(requests, evioCSKeyCodeV2) || errors.Is(tc.err, ErrInstance) && slices.Contains(requests, evioCGKeyCodeV2) {
				t.Fatalf("inspection issued disallowed requests: %x", requests)
			}
		})
	}
}

func TestInspectionTransportRefusesWrite(t *testing.T) {
	f := openFixture(t)
	tr, err := openPair(t.Context(), f.k, f.sysRoot, f.devRoot, inspectionOnly)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tr.Close(); err != nil {
			t.Error(err)
		}
	})
	f.k.clearRequests()
	if err := tr.Write(t.Context(), f.ids()[0], capsScan, inputplan.KeyF5); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("write = %v; want read-only refusal", err)
	}
	if got := f.k.requests(); len(got) != 0 {
		t.Fatalf("write on read-only transport issued requests: %x", got)
	}
}
