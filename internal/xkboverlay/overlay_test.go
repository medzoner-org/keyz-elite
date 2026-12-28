// Package xkboverlay models the Xorg 21.1.22 overlay proposal in ADR 0003.
// Test only: no connection to X, event stream or system keymap.
package xkboverlay

import (
	"context"
	"errors"
	"testing"
)

// XKB key names, not Linux EV_KEY codes or layout-dependent keysyms.
type keyName string

const (
	caps keyName = "<CAPS>"
	f5   keyName = "<FK05>"
)

type keymap struct {
	overlay1Target keyName
	enabled        bool
}

type keyboard struct {
	keymap
	wasOverlaid bool // overlay_perkey_state for <CAPS>, outside the copied map
	autoReset   bool // one client's reset-to-off registration for this device
}

// Translation only. XKB or XI may discard an unmatched release before delivery.
func (k *keyboard) translate(release bool) keyName {
	if k.overlay1Target == "" {
		return caps
	}
	redirect := k.enabled || k.wasOverlaid
	k.wasOverlaid = redirect && !release
	if redirect {
		return k.overlay1Target
	}
	return caps
}

func (k *keyboard) press() keyName   { return k.translate(false) }
func (k *keyboard) release() keyName { return k.translate(true) }
func (k *keyboard) disable()         { k.enabled = false }

// XkbRemoveResourceClient resets controls, not the installed behavior.
func (k *keyboard) disconnect() {
	if k.autoReset {
		k.enabled = false
		k.autoReset = false
	}
}

// Assume a dedicated, preconfigured Overlay1. Never replace an existing map.
func (k *keyboard) begin() error {
	if k.overlay1Target != f5 || k.enabled || k.autoReset {
		return errors.New("expected a reserved, inactive Caps to F5 overlay")
	}
	k.autoReset = true
	k.enabled = true
	return nil
}

func (k *keyboard) preview(ctx context.Context, observe func()) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := k.begin(); err != nil {
		return err
	}
	observe()
	k.disable()
	return ctx.Err()
}

func TestOverlayRelease(t *testing.T) {
	for _, path := range []string{"expiry", "cancel", "disconnect"} {
		t.Run(path, func(t *testing.T) {
			t.Run("held", func(t *testing.T) { checkRelease(t, path, true) })
			t.Run("last-press", func(t *testing.T) { checkRelease(t, path, false) })
		})
	}
}

func checkRelease(t *testing.T, path string, held bool) {
	t.Helper()
	k := keyboard{keymap: keymap{overlay1Target: f5}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	observe := func() {
		if !k.autoReset || !k.enabled {
			t.Fatal("preview active without a reset registration")
		}
		if held && k.press() != f5 {
			t.Fatal("expected F5 before stop request")
		}
		if path == "cancel" {
			cancel()
		}
		// Last server transition before disable, after any client-side check.
		if !held && k.press() != f5 {
			t.Fatal("expected F5 immediately before disable")
		}
	}
	switch path {
	case "disconnect":
		if err := k.begin(); err != nil {
			t.Fatal(err)
		}
		observe()
		k.disconnect() // no client cleanup or explicit disable
	case "expiry", "cancel":
		defer k.disconnect() // assert the explicit disable while still connected
		if err := k.preview(ctx, observe); !errors.Is(err, ctx.Err()) {
			t.Fatalf("preview = %v, want %v", err, ctx.Err())
		}
	}
	if k.enabled || k.autoReset != (path != "disconnect") || k.overlay1Target != f5 {
		t.Fatalf("unexpected server state after stop: %+v", k)
	}
	if held && k.press() != f5 {
		t.Fatal("repeat did not preserve F5")
	}
	if k.release() != f5 || k.wasOverlaid {
		t.Fatal("held key did not finish as F5")
	}
	if k.press() != caps || k.release() != caps {
		t.Fatal("next press did not revert to Caps")
	}
}

func TestRefuseUnpreparedOrBusyOverlay(t *testing.T) {
	for _, k := range []keyboard{
		{},
		{keymap: keymap{overlay1Target: "<FK06>"}},
		{keymap: keymap{overlay1Target: f5, enabled: true}},
		{keymap: keymap{overlay1Target: f5}, autoReset: true},
	} {
		before := k
		if k.begin() == nil || k != before {
			t.Fatalf("did not preserve unavailable overlay: %+v", before)
		}
	}
}

// Counterexamples: passing these tests documents blockers, not safe behavior.
func TestActivationDuringCapsPressMismatchesRelease(t *testing.T) {
	k := keyboard{keymap: keymap{overlay1Target: f5}}
	down := k.press()
	if err := k.begin(); err != nil {
		t.Fatal(err)
	}
	if down != caps || k.release() != f5 {
		t.Fatal("expected mismatched Caps/F5 translation when enabling mid-press")
	}
}

func TestRemovingBehaviorLosesF5Release(t *testing.T) {
	k := keyboard{keymap: keymap{overlay1Target: f5, enabled: true}}
	down := k.press()
	k.disable()
	k.overlay1Target = ""
	if down != f5 || k.release() != caps {
		t.Fatal("expected mismatched F5/Caps translation after removing the behavior")
	}
}

func TestSwitchToSecondKeyboardWhileHeld(t *testing.T) {
	keyz := keyboard{keymap: keymap{overlay1Target: f5, enabled: true}}
	other := keyboard{}
	master := keyboard{keymap: keyz.keymap}
	if keyz.press() != f5 || master.press() != f5 {
		t.Fatal("expected F5 on both paths")
	}
	master.keymap = other.keymap
	if other.press() != caps || master.press() != caps || other.release() != caps || master.release() != caps {
		t.Fatal("second keyboard without overlay behavior must keep Caps")
	}
	keyz.disable()
	master.keymap = keyz.keymap
	if keyz.release() != f5 || master.release() != f5 {
		t.Fatal("lost F5 release across a keyboard switch")
	}
}

func TestActivationDoesNotRefreshCurrentMasterCopy(t *testing.T) {
	keyz := keyboard{keymap: keymap{overlay1Target: f5}}
	master := keyboard{keymap: keyz.keymap} // KEYZ already the current source
	if err := keyz.begin(); err != nil {
		t.Fatal(err)
	}
	if keyz.press() != f5 || master.press() != caps {
		t.Fatal("expected the master to retain the inactive control")
	}
}

func TestDeviceResetDoesNotResetMasterCopy(t *testing.T) {
	t.Run("disable", func(t *testing.T) { checkStaleMaster(t, (*keyboard).disable) })
	t.Run("disconnect", func(t *testing.T) { checkStaleMaster(t, (*keyboard).disconnect) })
}

func checkStaleMaster(t *testing.T, stop func(*keyboard)) {
	t.Helper()
	keyz := keyboard{keymap: keymap{overlay1Target: f5}}
	if err := keyz.begin(); err != nil {
		t.Fatal(err)
	}
	// CopyKeyClass on source switch copies controls, not client resources.
	master := keyboard{keymap: keyz.keymap}
	if keyz.press() != f5 || master.press() != f5 {
		t.Fatal("expected F5 on both paths")
	}
	stop(&keyz)
	if keyz.release() != f5 || master.release() != f5 {
		t.Fatal("held F5 was not released")
	}
	if keyz.press() != caps || master.press() != f5 {
		t.Fatal("expected a stale master control until the next source switch")
	}
}
