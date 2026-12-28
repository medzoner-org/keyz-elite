package engine

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"keyz-elite-400/internal/keyz"
)

const (
	keymapOp = 0x03
	macroOp  = 0x05
)

// keysDevice stores what it receives, as the keyboard does. onWrite can alter
// or refuse the nth write.
type keysDevice struct {
	keys    Keys
	profile keyz.Profile
	command keyz.Report
	writes  []byte
	onWrite func(d *keysDevice, n int) error
	// stall makes the nth write wait until its context expires.
	stall int
	// onProfile runs after the nth lighting read.
	onProfile    func(n int)
	profileReads int
}

func (d *keysDevice) Send(ctx context.Context, report keyz.Report) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.command = report
	if report[1] != keymapOp && report[1] != macroOp {
		return nil
	}
	d.writes = append(d.writes, report[1])
	if len(d.writes) == d.stall {
		<-ctx.Done()
		return ctx.Err()
	}
	if d.onWrite != nil {
		if err := d.onWrite(d, len(d.writes)); err != nil {
			return err
		}
	}
	if report[1] == macroOp {
		d.keys.Macros = keyz.MacroBlock(report[8:260])
		return nil
	}
	d.keys.Base = keyz.Keymap(report[8:])
	return nil
}

func (d *keysDevice) Receive(context.Context) ([]byte, error) {
	reply := slices.Clone(d.command[:8])
	prefix := d.keys.Base.Prefix()
	switch d.command {
	case keyz.IdentityQuery().Report():
		return append(reply, 6, 0, 0, 0, 0, 0x40), nil
	case keyz.ProfileQuery().Report():
		d.profileReads++
		if d.onProfile != nil {
			d.onProfile(d.profileReads)
		}
		return append(reply, d.profile[:]...), nil
	case keyz.KeymapQuery().Report():
		return append(reply, prefix[:]...), nil
	case keyz.MacroQuery().Report():
		return append(reply, d.keys.Macros[:]...), nil
	}
	return nil, errors.New("unexpected request")
}

func keysFixture(t *testing.T) (*keysDevice, Keys, Keys) {
	t.Helper()
	previous, target := FactoryKeys(), FactoryKeys()
	if err := errors.Join(
		previous.Base.Assign("k-tab", keyz.KeyAction(4)),
		target.Base.Assign("k-caps", keyz.KeyAction(0x3e)),
	); err != nil {
		t.Fatal(err)
	}
	target.Macros[0] = 4
	profile, _ := fixture()
	return &keysDevice{keys: previous, profile: profile}, previous, target
}

func TestApplyKeysStoresMacrosBeforeKeys(t *testing.T) {
	device, _, target := keysFixture(t)
	if err := ApplyKeys(t.Context(), device, target); err != nil {
		t.Fatal(err)
	}
	if device.keys != target || !slices.Equal(device.writes, []byte{macroOp, keymapOp}) {
		t.Fatalf("writes %v", device.writes)
	}
	snapshot, err := ReadKeys(t.Context(), device)
	if err != nil || snapshot != target.snapshot() {
		t.Fatalf("snapshot: %v", err)
	}
}

func TestApplyKeysRollsBackKeysBeforeMacros(t *testing.T) {
	lost := errors.New("link lost")
	for name, tt := range map[string]struct {
		onWrite func(cancel func()) func(*keysDevice, int) error
		writes  []byte
	}{
		"macro write fails": {func(func()) func(*keysDevice, int) error {
			return func(_ *keysDevice, n int) error {
				if n == 1 {
					return lost
				}
				return nil
			}
		}, []byte{macroOp, macroOp}},
		"macro write lands then fails": {func(func()) func(*keysDevice, int) error {
			return func(d *keysDevice, n int) error {
				if n == 1 {
					d.keys.Macros[0] = 9
					return lost
				}
				return nil
			}
		}, []byte{macroOp, macroOp}},
		"interrupted after the macros": {func(cancel func()) func(*keysDevice, int) error {
			return func(_ *keysDevice, n int) error {
				if n == 1 {
					cancel()
				}
				return nil
			}
		}, []byte{macroOp, macroOp}},
		"key write fails": {func(func()) func(*keysDevice, int) error {
			return func(_ *keysDevice, n int) error {
				if n == 2 {
					return lost
				}
				return nil
			}
		}, []byte{macroOp, keymapOp, keymapOp, macroOp}},
		"interrupted": {func(cancel func()) func(*keysDevice, int) error {
			return func(_ *keysDevice, n int) error {
				if n == 2 {
					cancel()
				}
				return nil
			}
		}, []byte{macroOp, keymapOp, keymapOp, macroOp}},
	} {
		t.Run(name, func(t *testing.T) {
			device, previous, target := keysFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			device.onWrite = tt.onWrite(cancel)
			err := ApplyKeys(ctx, device, target)
			if !errors.Is(err, ErrKeysRolledBack) || errors.Is(err, ErrKeysNotRestored) {
				t.Fatalf("error %v", err)
			}
			if device.keys != previous || !slices.Equal(device.writes, tt.writes) {
				t.Fatalf("not rolled back; writes %v", device.writes)
			}
		})
	}
}

func TestApplyKeysReportsUnconfirmedRollback(t *testing.T) {
	device, _, target := keysFixture(t)
	device.onWrite = func(d *keysDevice, n int) error {
		if n >= 2 {
			return errors.New("link lost")
		}
		return nil
	}
	if err := ApplyKeys(t.Context(), device, target); !errors.Is(err, ErrKeysNotRestored) {
		t.Fatalf("error %v", err)
	}
}

func TestApplyKeysRejectsLightingSideEffect(t *testing.T) {
	device, previous, target := keysFixture(t)
	device.onWrite = func(d *keysDevice, _ int) error {
		d.profile[78] = 12
		return nil
	}
	err := ApplyKeys(t.Context(), device, target)
	if !errors.Is(err, ErrKeysLighting) || errors.Is(err, ErrKeysNotRestored) || device.keys != previous {
		t.Fatalf("error %v", err)
	}
}

// A blocking ioctl can outlive its deadline, and a write can land yet fail.
func TestApplyKeysTrustsReadbackAfterLateWrites(t *testing.T) {
	device, previous, target := keysFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	device.onWrite = func(d *keysDevice, n int) error {
		if n == 2 {
			<-ctx.Done()
		}
		if n == 3 {
			d.keys.Base = previous.Base
			return context.DeadlineExceeded
		}
		return nil
	}
	if err := ApplyKeys(ctx, device, target); !errors.Is(err, ErrKeysRolledBack) || errors.Is(err, ErrKeysNotRestored) {
		t.Fatalf("error %v", err)
	}
	if device.keys != previous || !slices.Equal(device.writes, []byte{macroOp, keymapOp, keymapOp, macroOp}) {
		t.Fatalf("restore step skipped; writes %v", device.writes)
	}
}

func TestApplyKeysKeepsBaseWhenItsWriteWasNotSubmitted(t *testing.T) {
	device, previous, target := keysFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	device.onProfile = func(n int) {
		if n == 4 { // Last read which verifies the macros.
			cancel()
		}
	}
	err := ApplyKeys(ctx, device, target)
	if !errors.Is(err, errNotSubmitted) || !errors.Is(err, ErrKeysRolledBack) {
		t.Fatalf("error %v", err)
	}
	if device.keys != previous || !slices.Equal(device.writes, []byte{macroOp, macroOp}) {
		t.Fatalf("base layer rewritten; writes %v", device.writes)
	}
}

func TestApplyKeysWritesNothingAfterCancellation(t *testing.T) {
	device, previous, target := keysFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := ApplyKeys(ctx, device, target)
	if err == nil || errors.Is(err, ErrKeysRolledBack) || errors.Is(err, ErrKeysNotRestored) || len(device.writes) != 0 || device.keys != previous {
		t.Fatalf("error %v, writes %v", err, device.writes)
	}
}

func TestApplyKeysBoundsEachWrite(t *testing.T) {
	for name, tt := range map[string]struct {
		stall    int
		keyWrite error
		writes   []byte
	}{
		"forward":  {stall: 2, writes: []byte{macroOp, keymapOp, keymapOp, macroOp}},
		"rollback": {stall: 3, keyWrite: errors.New("link lost"), writes: []byte{macroOp, keymapOp, keymapOp, macroOp}},
	} {
		t.Run(name, func(t *testing.T) {
			device, previous, target := keysFixture(t)
			device.stall = tt.stall
			device.onWrite = func(_ *keysDevice, n int) error {
				if n == 2 {
					return tt.keyWrite
				}
				return nil
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			err := ApplyKeys(ctx, device, target)
			if ctx.Err() != nil || !errors.Is(err, ErrKeysRolledBack) {
				t.Fatalf("error %v", err)
			}
			if device.keys != previous || !slices.Equal(device.writes, tt.writes) {
				t.Fatalf("not rolled back; writes %v", device.writes)
			}
		})
	}
}
