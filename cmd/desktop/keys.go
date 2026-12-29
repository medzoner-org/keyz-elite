package main

import (
	"errors"
	"log/slog"
	"os"
	"strings"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyconfig"
	"keyz-elite-400/internal/privatefile"
)

const keysConfigurationName = "keys-configuration.json"

var (
	errKeysDisabled    = errors.New("keys-disabled")
	errKeysInvalid     = errors.New("keys-invalid")
	errKeysNotSaved    = errors.New("keys-not-saved")
	errKeysNotWritten  = errors.New("keys-not-written")
	errKeysLighting    = errors.New("keys-lighting-changed")
	errKeysRolledBack  = errors.New("keys-rolled-back")
	errKeysNotRestored = errors.New("keys-not-restored")
)

// KeysConfiguration describes what the interface can edit. Document is the
// last configuration verified from this computer, not a reading of the keyboard.
type KeysConfiguration struct {
	Document string             `json:"document"`
	Choices  []keyconfig.Choice `json:"choices"`
}

func (k *Keyboard) KeysConfiguration() (KeysConfiguration, error) {
	root, err := k.drawings()
	if err != nil {
		return KeysConfiguration{}, errors.New("keys-configuration-unavailable")
	}
	defer root.Close()
	raw, err := privatefile.Read(root, keysConfigurationName, keyconfig.MaxBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("key configuration unreadable")
		return KeysConfiguration{}, errors.New("keys-configuration-unavailable")
	}
	return KeysConfiguration{Document: string(raw), Choices: keyconfig.Choices()}, nil
}

// ApplyKeys replaces every assignment and macro stored in the keyboard. An
// empty configuration restores the factory keys. The configuration is saved once
// verified; errKeysNotSaved therefore means that the keyboard was changed.
func (k *Keyboard) ApplyKeys(document string) (bool, error) {
	err := k.applyKeys(document)
	slog.Info("hardware key application", "confirmed", err == nil)
	return err == nil, err
}

func (k *Keyboard) applyKeys(document string) error {
	keys, err := keyconfig.Decode(strings.NewReader(document))
	if err != nil {
		return errKeysInvalid
	}
	if err := k.checkReplacePolicy(); err != nil {
		return errKeysDisabled
	}
	ctx, finish, err := k.beginOperation(applyOperation)
	if err != nil {
		return errKeysNotWritten
	}
	defer finish()
	device, _, err := k.openForApply(ctx)
	if err != nil {
		return publicKeysError(err)
	}
	defer closeEffectSession(device)
	if err := engine.ApplyKeys(ctx, device, keys); err != nil {
		return publicKeysError(err)
	}
	if err := k.saveKeys(document); err != nil {
		slog.Warn("keys stored in the keyboard, but configuration not saved")
		return errKeysNotSaved
	}
	return nil
}

func publicKeysError(err error) error {
	switch {
	case err == errLightingAccess, err == errLightingNoKeyboard:
		return err
	case errors.Is(err, engine.ErrKeysNotRestored):
		return errKeysNotRestored
	case errors.Is(err, engine.ErrKeysLighting):
		return errKeysLighting
	case errors.Is(err, engine.ErrKeysRolledBack):
		return errKeysRolledBack
	default:
		return errKeysNotWritten
	}
}

func (k *Keyboard) saveKeys(document string) error {
	root, err := k.drawings()
	if err != nil {
		return err
	}
	defer root.Close()
	return privatefile.Replace(root, keysConfigurationName, []byte(document))
}
