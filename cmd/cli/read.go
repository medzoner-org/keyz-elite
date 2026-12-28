package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidraw"
)

const ioBudget = 5*time.Second + engine.RetryBudget

// discover is indirected so tests can prove that invalid input never reaches
// the device.
var discover = hidraw.Discover

func writePaths(paths []string, out io.Writer) error {
	if paths == nil {
		paths = []string{}
	}
	return json.NewEncoder(out).Encode(paths)
}

func onlyKeyboard(paths []string) (string, error) {
	if len(paths) != 1 {
		return "", fmt.Errorf("%d candidate interface(s); connect only one KEYZ over USB", len(paths))
	}
	return paths[0], nil
}

func withDevice(ctx context.Context, path string, use func(engine.Transport) error) (err error) {
	device, err := hidraw.Open(ctx, path)
	if err != nil {
		return err
	}
	// The lock is released only after every operation, including the preview
	// restoration, has returned.
	defer func() { err = errors.Join(err, device.Close()) }()
	return use(device)
}

// readKeyboard runs the commands which only read, on every system.
func readKeyboard(ctx context.Context, device engine.Transport, cmd string, out io.Writer) error {
	switch cmd {
	case "identify":
		if err := engine.Identify(ctx, device); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Wired KEYZ signature confirmed.")
		return err
	case "status", "animation", "power":
	default:
		return fmt.Errorf("unsupported command: %s", cmd)
	}
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	var view any
	switch cmd {
	case "animation":
		view, err = profile.ObserveAnimation()
	case "power":
		view, err = profile.PowerSettings()
	case "status":
		view, err = profile.Status()
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(view)
}
