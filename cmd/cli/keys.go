package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"syscall"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyconfig"
	"keyz-elite-400/internal/keyz"
)

const (
	acceptKeyLoss = "--accept-key-loss"
	keysUsage     = "Usage: keyz keys status | keys apply " + acceptKeyLoss + " FILE | keys reset " + acceptKeyLoss + "\n" +
		"  apply and reset replace every key assignment and macro stored in the keyboard"
)

type keysReport struct {
	ReadableSlots int          `json:"readable_slots"`
	Changed       []keyz.KeyID `json:"changed_keys"`
	Macros        bool         `json:"macros_stored"`
}

func keysCommand(ctx context.Context, args []string, out io.Writer) error {
	if slices.Equal(args, []string{"status"}) {
		return withKeyboard(ctx, hidpolicy.Read, func(device engine.Transport) error {
			return keysStatus(ctx, device, out)
		})
	}
	if slices.Equal(args, []string{"reset", acceptKeyLoss}) {
		return writeKeys(ctx, engine.FactoryKeys(), "Factory keys sent and readable part verified.", out)
	}
	if len(args) != 3 || args[0] != "apply" || args[1] != acceptKeyLoss || !usablePath(args[2]) {
		return errors.New(keysUsage)
	}
	keys, err := loadKeys(args[2])
	if err != nil {
		return err
	}
	return writeKeys(ctx, keys, "Keys and macros sent and readable part verified.", out)
}

func loadKeys(path string) (engine.Keys, error) {
	// O_NONBLOCK keeps a FIFO from hanging the command. Windows ignores it.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return engine.Keys{}, err
	}
	defer file.Close()
	return keyconfig.Decode(file)
}

func writeKeys(ctx context.Context, keys engine.Keys, done string, out io.Writer) error {
	return withKeyboard(ctx, hidpolicy.Write, func(device engine.Transport) error {
		if err := engine.ApplyKeys(ctx, device, keys); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, done)
		return err
	})
}

func keysStatus(ctx context.Context, device engine.Transport, out io.Writer) error {
	snapshot, err := engine.ReadKeys(ctx, device)
	if err != nil {
		return err
	}
	changed := snapshot.Base.Changed()
	slices.Sort(changed)
	return json.NewEncoder(out).Encode(keysReport{
		ReadableSlots: keyz.ReadableKeys,
		Changed:       changed,
		Macros:        snapshot.Macros != keyz.MacroBlock{},
	})
}
