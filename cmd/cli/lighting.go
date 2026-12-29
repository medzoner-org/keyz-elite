package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

// spec is a fully validated command: no HID access happens before it exists.
type spec struct {
	cmd    string
	path   string
	change keyz.Change
}

// untilStopped cancels the context on a stop signal, so that a preview can still
// restore the lighting.
func untilStopped(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

// runKeyboard runs a validated command on the only connected keyboard.
func runKeyboard(ctx context.Context, command spec, out io.Writer) error {
	if err := checkPaths(command); err != nil {
		return err
	}
	paths, err := discover()
	if err != nil {
		return err
	}
	if command.cmd == "discover" {
		return writePaths(paths, out)
	}
	path, err := onlyKeyboard(paths)
	if err != nil {
		return err
	}
	return withDevice(ctx, path, func(device engine.Transport) error {
		return operate(ctx, device, command, out)
	})
}

func isPreview(cmd string) bool {
	return cmd == "preview" || cmd == "preview-speed" || cmd == "preview-colorful"
}

func hardwareAccess(cmd string) hidpolicy.Access {
	switch cmd {
	case "discover", "identify", "status", "receiver-status", "receiver-diagnose", "remap-preflight", "remap-recovery-status", "animation", "power", "backup":
		return hidpolicy.Read
	case "restore", "brightness", "effect", "debounce", "preview", "preview-speed", "preview-colorful":
		return hidpolicy.Write
	default:
		return 0
	}
}

// validateArgs checks arity, the percentage range before any narrowing
// conversion, the effect name, and the path syntax.
func validateArgs(args []string) (spec, error) {
	if len(args) == 1 {
		switch args[0] {
		case "discover", "diagnose", "identify", "status", "receiver-status", "receiver-diagnose", "remap-preflight", "remap-recovery-status", "animation", "power", "effects":
			return spec{cmd: args[0]}, nil
		}
	}
	if len(args) == 2 && (args[0] == "backup" || args[0] == "restore") && usablePath(args[1]) {
		return spec{cmd: args[0], path: args[1]}, nil
	}
	if len(args) == 3 && (isSetting(args[0]) || isPreview(args[0])) {
		if !usablePath(args[2]) {
			return spec{}, errors.New(usage)
		}
		change, err := newChange(args[0], args[1])
		if err != nil {
			return spec{}, err
		}
		return spec{cmd: args[0], path: args[2], change: change}, nil
	}
	return spec{}, errors.New(usage)
}

func isSetting(cmd string) bool {
	return slices.Contains([]string{"brightness", "effect", "debounce"}, cmd)
}

func usablePath(path string) bool { return path != "" && path != "-" }

func newChange(cmd, value string) (change keyz.Change, err error) {
	switch cmd {
	case "preview-speed":
		level, err := strconv.Atoi(value)
		if err != nil || level < 1 || level > 5 {
			return change, errors.New("speed must be an integer from 1 to 5")
		}
		return keyz.SpeedPreview(keyz.AnimationSpeed(level))
	case "preview-colorful":
		if value != "on" && value != "off" {
			return change, errors.New("colorful must be on or off")
		}
		return keyz.ColorfulPreview(value == "on"), nil
	case "debounce":
		level, err := strconv.Atoi(value)
		if err != nil {
			return change, errors.New("debounce must be an integer from 1 to 5")
		}
		return keyz.DebounceChange(level)
	case "effect", "preview":
		return keyz.EffectChange(value)
	}
	level, err := parsePercentage(value)
	if err != nil {
		return change, err
	}
	return keyz.BrightnessChange(keyz.Brightness(level))
}

func parsePercentage(raw string) (int, error) {
	level, err := strconv.Atoi(raw)
	if err != nil || level < 0 || level > 100 {
		return 0, fmt.Errorf("invalid percentage %q: expected an integer from 0 to 100", raw)
	}
	return level, nil
}

// checkPaths validates the backup file before any device is opened.
func checkPaths(command spec) error {
	switch command.cmd {
	case "backup":
		return checkNewBackup(command.path)
	case "restore", "brightness", "effect", "debounce", "preview", "preview-speed", "preview-colorful":
		return engine.CheckBackup(command.path)
	}
	return nil
}

func checkNewBackup(path string) error {
	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("backup already exists: %s", path)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("backup path unavailable: %w", err)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil || !info.IsDir() {
		return fmt.Errorf("backup directory unavailable: %s", filepath.Dir(path))
	}
	return nil
}

func operate(ctx context.Context, device engine.Transport, command spec, out io.Writer) error {
	switch command.cmd {
	case "restore":
		if err := engine.Restore(ctx, device, command.path); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Backup profile present and verified.")
		return err
	case "brightness", "effect", "debounce", "preview", "preview-speed", "preview-colorful":
		return applyLighting(ctx, device, command, out)
	}
	if command.cmd != "backup" {
		return readKeyboard(ctx, device, command.cmd, out)
	}
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	return engine.SaveBackup(command.path, profile)
}

func applyLighting(ctx context.Context, device engine.Transport, command spec, out io.Writer) error {
	if isPreview(command.cmd) {
		if err := engine.PreviewLighting(ctx, device, command.path, command.change); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Preview finished; setting restored.")
		return err
	}
	if err := engine.ApplyLighting(ctx, device, command.path, command.change); err != nil {
		return err
	}
	message := "Setting applied and kept."
	if command.cmd == "debounce" {
		message = "Requested setting confirmed in the profile; its effect was not checked."
	}
	_, err := fmt.Fprintln(out, message)
	return err
}

// withKeyboard runs use on the only connected keyboard, if the policy allows it.
func withKeyboard(ctx context.Context, access hidpolicy.Access, use func(engine.Transport) error) error {
	if err := hidpolicy.Check(access); err != nil {
		return err
	}
	paths, err := discover()
	if err != nil {
		return err
	}
	path, err := onlyKeyboard(paths)
	if err != nil {
		return err
	}
	return withDevice(ctx, path, use)
}
