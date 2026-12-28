package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"keyz-elite-400/internal/keyz"
)

const (
	keysWriteDelay = 300 * time.Millisecond
	keysSendBudget = 2 * time.Second             // One write, even after a cancellation.
	keysReadBudget = 4*time.Second + RetryBudget // Readback after a rollback.
)

// Any other error of ApplyKeys means that nothing was written.
var (
	ErrKeysRolledBack  = errors.New("keys not stored; the previous readable state was restored")
	ErrKeysNotRestored = errors.New("keys not restored; run keyz keys reset --accept-key-loss")
	// ErrKeysLighting means that the keys were restored, but not the lighting.
	ErrKeysLighting = errors.New("keys not stored; the previous readable state was restored, but the lighting changed or could not be read")

	errNotSubmitted = errors.New("write not submitted")
)

// Keys is what the keyboard plays by itself: its base layer and its macros.
type Keys struct {
	Base   keyz.Keymap
	Macros keyz.MacroBlock
}

// KeysSnapshot is the readable part of Keys.
type KeysSnapshot struct {
	Base   keyz.KeyPrefix
	Macros keyz.MacroBlock
}

func FactoryKeys() Keys { return Keys{Base: keyz.FactoryKeymap()} }

func (k Keys) snapshot() KeysSnapshot { return KeysSnapshot{Base: k.Base.Prefix(), Macros: k.Macros} }

func ReadKeys(ctx context.Context, device Transport) (KeysSnapshot, error) {
	if err := Identify(ctx, device); err != nil {
		return KeysSnapshot{}, err
	}
	return readKeys(ctx, device)
}

// ApplyKeys writes the macros, then the whole base layer. Slots which cannot be
// read back always receive the value in target. On failure, the readable part
// returns to its previous state. The others return to the factory one, but only
// if a write of the base layer was attempted.
func ApplyKeys(ctx context.Context, device Transport, target Keys) error {
	profile, err := ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	before, err := readKeys(ctx, device)
	if err != nil {
		return err
	}
	previous := Keys{Base: keyz.FactoryKeymap().WithPrefix(before.Base), Macros: before.Macros}
	err = storeMacros(ctx, device, target.Macros, before.Base, profile)
	if errors.Is(err, errNotSubmitted) {
		return err
	}
	if err != nil {
		return errors.Join(err, rollbackKeys(ctx, device, previous, profile, previous.Macros.Report()))
	}
	err = storeBase(ctx, device, target, profile)
	if errors.Is(err, errNotSubmitted) {
		return errors.Join(err, rollbackKeys(ctx, device, previous, profile, previous.Macros.Report()))
	}
	if err != nil {
		// Keys first: none may keep pointing at a macro that is about to change.
		return errors.Join(err, rollbackKeys(ctx, device, previous, profile, previous.Base.Report(), previous.Macros.Report()))
	}
	return nil
}

func storeMacros(ctx context.Context, device Transport, macros keyz.MacroBlock, base keyz.KeyPrefix, profile keyz.Profile) error {
	if err := send(ctx, device, macros.Report()); err != nil {
		return fmt.Errorf("macro write: %w", err)
	}
	return checkState(ctx, device, KeysSnapshot{Base: base, Macros: macros}, profile)
}

func storeBase(ctx context.Context, device Transport, target Keys, profile keyz.Profile) error {
	if err := send(ctx, device, target.Base.Report()); err != nil {
		return fmt.Errorf("key write: %w", err)
	}
	return checkState(ctx, device, target.snapshot(), profile)
}

// rollbackKeys always returns ErrKeysRolledBack, ErrKeysLighting or
// ErrKeysNotRestored. A write reported as failed may still have landed, so every
// report is sent and only the final readback decides.
func rollbackKeys(ctx context.Context, device Transport, previous Keys, profile keyz.Profile, reports ...keyz.Report) error {
	ctx = context.WithoutCancel(ctx)
	var failures error
	for _, report := range reports {
		failures = errors.Join(failures, send(ctx, device, report))
	}
	ctx, cancel := context.WithTimeout(ctx, keysReadBudget)
	defer cancel()
	if err := checkKeys(ctx, device, previous.snapshot()); err != nil {
		return errors.Join(ErrKeysNotRestored, failures, err)
	}
	if err := checkLighting(ctx, device, profile); err != nil {
		return errors.Join(ErrKeysLighting, err)
	}
	return ErrKeysRolledBack
}

// send returns errNotSubmitted only if the device received nothing. Once
// submitted, the write ignores cancellation, has its own budget and always gets
// its settle delay: an error or a late return does not prove it was ignored.
func send(ctx context.Context, device Transport, report keyz.Report) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", errNotSubmitted, err)
	}
	ctx = context.WithoutCancel(ctx)
	sending, cancel := context.WithTimeout(ctx, keysSendBudget)
	defer cancel()
	return errors.Join(device.Send(sending, report), wait(ctx, keysWriteDelay))
}

func checkState(ctx context.Context, device Transport, expected KeysSnapshot, profile keyz.Profile) error {
	if err := checkKeys(ctx, device, expected); err != nil {
		return err
	}
	return checkLighting(ctx, device, profile)
}

func checkKeys(ctx context.Context, device Transport, expected KeysSnapshot) error {
	current, err := readKeys(ctx, device)
	if err != nil {
		return err
	}
	if current != expected {
		return errors.New("the keys read back do not match")
	}
	return nil
}

func checkLighting(ctx context.Context, device Transport, profile keyz.Profile) error {
	lighting, err := readStable(ctx, device)
	if err != nil {
		return err
	}
	if lighting != profile {
		return errors.New("the lighting profile changed while writing keys")
	}
	return nil
}

func readKeys(ctx context.Context, device Transport) (KeysSnapshot, error) {
	first, err := readKeysOnce(ctx, device)
	if err != nil {
		return KeysSnapshot{}, err
	}
	second, err := readKeysOnce(ctx, device)
	if err != nil {
		return KeysSnapshot{}, err
	}
	if first != second {
		return KeysSnapshot{}, errors.New("the two key reads differ")
	}
	return first, nil
}

func readKeysOnce(ctx context.Context, device Transport) (KeysSnapshot, error) {
	reply, err := exchange(ctx, device, keyz.KeymapQuery())
	if err != nil {
		return KeysSnapshot{}, fmt.Errorf("key read: %w", err)
	}
	base, err := keyz.ParseKeymap(reply)
	if err != nil {
		return KeysSnapshot{}, err
	}
	reply, err = exchange(ctx, device, keyz.MacroQuery())
	if err != nil {
		return KeysSnapshot{}, fmt.Errorf("macro read: %w", err)
	}
	macros, err := keyz.ParseMacros(reply)
	return KeysSnapshot{Base: base, Macros: macros}, err
}
