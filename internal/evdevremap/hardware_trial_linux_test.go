//go:build keyz_evdev_trial

package evdevremap

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

type trialAction string

const (
	trialBaseline  trialAction = "read-baseline"
	trialCycle     trialAction = "apply-and-undo"
	trialObserve   trialAction = "observe-eight-seconds"
	trialRestore   trialAction = "restore-original"
	trialClose     trialAction = "close-restored"
	trialInterrupt trialAction = "interrupt-before-second-write"
)

const interruptedTrialExit = 86

// interruptTrialKernel exists only in the tagged test binary. It stops the
// process before a second F5 write, after the engine has verified the first.
type interruptTrialKernel struct {
	kernel
	applied bool
	exit    func(int)
}

func (k *interruptTrialKernel) ioctl(fd int, req uintptr, data unsafe.Pointer) (int, error) {
	if req != evioCSKeyCodeV2 || (*inputKeymapEntry)(data).keycode != uint32(inputplan.KeyF5) {
		return k.kernel.ioctl(fd, req, data)
	}
	if k.applied {
		k.exit(interruptedTrialExit)
		return 0, errors.New("interruption hook returned unexpectedly")
	}
	result, err := k.kernel.ioctl(fd, req, data)
	k.applied = err == nil
	return result, err
}

var realKeyboardTrial = flag.String("keyz-evdev-trial", "", "explicit action for a supervised wired KEYZ trial")

func TestWiredHardwareTrial(t *testing.T) {
	action := trialAction(*realKeyboardTrial)
	if action == "" {
		t.Skip("no physical trial requested")
	}
	if err := checkTrial(action, os.Getenv(hidpolicy.Environment), os.Geteuid()); err != nil {
		t.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if action == trialBaseline {
		if err := verifyTrialBaseline(ctx, t); err != nil {
			t.Fatal(err)
		}
		return
	}
	path, err := evdevjournal.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		t.Fatal(err)
	}
	tx := remapTransaction{
		kernel: linuxKernel{}, sysRoot: "/sys/class/input", devRoot: "/dev/input",
		journalPath: path, bootID: strings.TrimSpace(string(boot)),
	}
	switch action {
	case trialCycle:
		err = tx.applyAndUndo(ctx)
	case trialObserve:
		err = tx.preview(ctx, func(ctx context.Context) error {
			t.Log("both interfaces are verified at F5 (63); eight-second observation interval before rollback")
			timer := time.NewTimer(8 * time.Second)
			defer timer.Stop()
			select {
			case <-timer.C:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	case trialInterrupt:
		tx.kernel = &interruptTrialKernel{kernel: tx.kernel, exit: os.Exit}
		if err = tx.applyAndUndo(ctx); err == nil {
			err = errors.New("expected interruption did not occur")
		}
	case trialRestore:
		err = tx.restore(ctx, remap.ConfirmRecovery)
	case trialClose:
		err = tx.closeRestored(ctx)
	}
	if err != nil {
		t.Fatalf("%s: %v; inspect recovery status before any retry", action, err)
	}
}

func verifyTrialBaseline(ctx context.Context, test *testing.T) (err error) {
	pair, err := openPair(ctx, linuxKernel{}, "/sys/class/input", "/dev/input", inspectionOnly)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, pair.Close()) }()
	for _, n := range pair.nodes {
		value, err := pair.Read(ctx, inputplan.InterfaceID(n.name), capsScan)
		if err != nil {
			return err
		}
		if value != inputplan.KeyCapsLock {
			return errors.New("original Caps Lock keycode not confirmed on both nodes")
		}
	}
	for _, n := range pair.nodes {
		if err := n.verify(pair.sysRoot); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	test.Log("read-only baseline verified: Caps Lock (58) on both interfaces")
	return nil
}

func checkTrial(action trialAction, mode string, uid int) error {
	if uid == 0 {
		return errors.New("do not run the KEYZ trial as root")
	}
	switch action {
	case trialCycle, trialObserve, trialRestore, trialInterrupt:
		if mode != "enabled" {
			return errors.New("this trial action requires explicit KEYZ_HID_MODE=enabled")
		}
	case trialBaseline, trialClose:
		if mode != "read-only" {
			return errors.New("this trial action requires KEYZ_HID_MODE=read-only")
		}
	default:
		return errors.New("unknown KEYZ trial action")
	}
	return nil
}

func TestHardwareTrialGuards(t *testing.T) {
	for _, tc := range []struct {
		action trialAction
		mode   string
		uid    int
		allow  bool
	}{
		{trialCycle, "", 1000, false},
		{trialCycle, "off", 1000, false},
		{trialCycle, "read-only", 1000, false},
		{trialCycle, "enabled", 0, false},
		{trialCycle, "enabled", 1000, true},
		{trialObserve, "read-only", 1000, false},
		{trialObserve, "enabled", 1000, true},
		{trialRestore, "enabled", 1000, true},
		{trialRestore, "read-only", 1000, false},
		{trialInterrupt, "read-only", 1000, false},
		{trialInterrupt, "enabled", 0, false},
		{trialInterrupt, "enabled", 1000, true},
		{trialBaseline, "read-only", 1000, true},
		{trialBaseline, "enabled", 1000, false},
		{trialClose, "enabled", 1000, false},
		{trialClose, "read-only", 1000, true},
		{"", "enabled", 1000, false},
		{"other", "enabled", 1000, false},
	} {
		if err := checkTrial(tc.action, tc.mode, tc.uid); (err == nil) != tc.allow {
			t.Errorf("action=%q mode=%q uid=%d: %v", tc.action, tc.mode, tc.uid, err)
		}
	}
}

func TestInterruptTrialStopsBeforeSecondWrite(t *testing.T) {
	f := openFixture(t)
	tx := newTransaction(t, f)
	exit := -1
	applied := 0
	f.k.onSet = func(_ string, code inputplan.KeyCode) {
		if code == inputplan.KeyF5 {
			applied++
		}
	}
	tx.kernel = &interruptTrialKernel{kernel: f.k, exit: func(code int) { exit = code }}
	if err := tx.applyAndUndo(t.Context()); err == nil || exit != interruptedTrialExit || applied != 1 {
		t.Fatalf("interruption: exit=%d, writes=%d, error=%v", exit, applied, err)
	}
	// A returning hook allows normal rollback, unlike os.Exit in the trial.
	entry, err := evdevjournal.Load(tx.journalPath)
	if err != nil {
		t.Fatal(err)
	}
	state, err := inspectRecovery(t.Context(), tx.kernel, tx.sysRoot, tx.devRoot, tx.bootID, entry)
	if err != nil || state != remap.RecoveryAlreadyRestored {
		t.Fatalf("returning hook must allow rollback: %v, %v", state, err)
	}
}
