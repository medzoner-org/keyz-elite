package main

import (
	"context"
	"encoding/json"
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
	"time"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/hidraw"
	"keyz-elite-400/internal/keyz"
)

const usage = "Usage: keyz discover | diagnose | identify | status | receiver-status | receiver-diagnose | remap-preflight | remap-recovery-status | animation | effects | backup PATH | " +
	"restore PATH | brightness PERCENTAGE BACKUP | effect NAME BACKUP | " +
	"power | sleep SECONDS|never BACKUP | debounce 1-5 BACKUP | " +
	"preview NAME BACKUP | preview-speed TIER BACKUP | preview-colorful on|off BACKUP\n" + profileUsage + "\n" + inputPlanUsage + "\n" + macroUsage + "\n" + keysUsage + "\n" + gamesUsage + "\nUsage: keyz version"

const (
	ioBudget = 5 * time.Second
	// keysBudget covers slow flash writes and their verification.
	keysBudget = 10 * time.Second
	// previewBudget covers the five second preview plus reads, write and
	// restoration, which run under the same context.
	previewBudget = 15 * time.Second
	// Receiver status allows 2s for identification then 5s per profile.
	receiverBudget = 15 * time.Second
	// The diagnosis makes twelve reads of at most 5s, with short pauses. This
	// deadline cannot interrupt a synchronous HID write which has started.
	receiverDiagnoseBudget = 65 * time.Second
)

// discover is indirected so tests can prove that invalid input never reaches
// the device.
var discover = hidraw.Discover

// spec is a fully validated command: no HID access happens before it exists.
type spec struct {
	cmd    string
	path   string
	change keyz.Change
}

func main() { os.Exit(execute()) }

func execute() int {
	ctx, stop := untilStopped(context.Background())
	defer stop()
	if budget := budgetFor(os.Args[1:]); budget > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, budget)
		defer cancel()
	}
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// untilStopped cancels the context on a stop signal, so that a preview can still
// restore the lighting.
func untilStopped(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

// budgetFor returns zero for a command which runs until it is interrupted.
func budgetFor(args []string) time.Duration {
	if len(args) > 1 && args[0] == "games" && args[1] == "watch" {
		return 0
	}
	if len(args) > 0 && isPreview(args[0]) {
		return previewBudget
	}
	if len(args) > 0 && args[0] == "keys" {
		return keysBudget
	}
	if len(args) > 0 && args[0] == "receiver-status" {
		return receiverBudget
	}
	if len(args) > 0 && args[0] == "receiver-diagnose" {
		return receiverDiagnoseBudget
	}
	return ioBudget
}

func isPreview(cmd string) bool {
	return cmd == "preview" || cmd == "preview-speed" || cmd == "preview-colorful"
}

func run(ctx context.Context, args []string, out io.Writer) error {
	return runWithInput(ctx, args, os.Stdin, out)
}

func runWithInput(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		_, err := fmt.Fprintln(out, "keyz", buildinfo.Read())
		return err
	}
	if len(args) > 0 && args[0] == "profile" {
		return profileCommand(args[1:], out)
	}
	if len(args) > 0 && args[0] == "input-plan" {
		return inputPlanCommand(args[1:], out)
	}
	if len(args) > 0 && args[0] == "macro" {
		return macroCommand(args[1:], in, out)
	}
	if len(args) > 0 && args[0] == "keys" {
		return keysCommand(ctx, args[1:], out)
	}
	if len(args) > 0 && args[0] == "games" {
		return gamesCommand(ctx, args[1:], out)
	}
	command, err := validateArgs(args)
	if err != nil {
		return err
	}
	if command.cmd == "effects" {
		return json.NewEncoder(out).Encode(keyz.Effects())
	}
	if command.cmd == "diagnose" {
		return diagnose(ctx, out)
	}
	if err := hidpolicy.Check(hardwareAccess(command.cmd)); err != nil {
		return err
	}
	if command.cmd == "receiver-status" {
		return receiverStatus(ctx, out)
	}
	if command.cmd == "receiver-diagnose" {
		return receiverDiagnose(ctx, out)
	}
	if command.cmd == "remap-recovery-status" {
		return remapRecoveryStatus(ctx, out)
	}
	if command.cmd == "remap-preflight" {
		return remapPreflight(ctx, out)
	}
	if err := checkPaths(command); err != nil {
		return err
	}
	paths, err := discover()
	if err != nil {
		return err
	}
	if command.cmd == "discover" {
		if paths == nil {
			paths = []string{}
		}
		return json.NewEncoder(out).Encode(paths)
	}
	path, err := onlyKeyboard(paths)
	if err != nil {
		return err
	}
	return withDevice(ctx, path, func(device engine.Transport) error {
		return operate(ctx, device, command, out)
	})
}

func onlyKeyboard(paths []string) (string, error) {
	if len(paths) != 1 {
		return "", fmt.Errorf("%d candidate interface(s); connect only one KEYZ over USB", len(paths))
	}
	return paths[0], nil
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

func hardwareAccess(cmd string) hidpolicy.Access {
	switch cmd {
	case "discover", "identify", "status", "receiver-status", "receiver-diagnose", "remap-preflight", "remap-recovery-status", "animation", "power", "backup":
		return hidpolicy.Read
	case "restore", "brightness", "effect", "sleep", "debounce", "preview", "preview-speed", "preview-colorful":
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
	return slices.Contains([]string{"brightness", "effect", "sleep", "debounce"}, cmd)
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
	case "sleep":
		return sleepChange(value)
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

func sleepChange(value string) (keyz.Change, error) {
	if value == "never" {
		return keyz.SleepChange(0)
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds == 0 {
		return keyz.Change{}, errors.New("sleep must be never, 30, 60, 90, 120, 180, 240, 300, 600, 900 or 1200 seconds")
	}
	return keyz.SleepChange(seconds)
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
	case "restore", "brightness", "effect", "sleep", "debounce", "preview", "preview-speed", "preview-colorful":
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

func operate(ctx context.Context, device engine.Transport, command spec, out io.Writer) error {
	switch command.cmd {
	case "restore":
		if err := engine.Restore(ctx, device, command.path); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Backup profile present and verified.")
		return err
	case "identify":
		if err := engine.Identify(ctx, device); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Wired KEYZ signature confirmed.")
		return err
	case "brightness", "effect", "sleep", "debounce", "preview", "preview-speed", "preview-colorful":
		return applyLighting(ctx, device, command, out)
	}
	if command.cmd != "backup" && command.cmd != "status" && command.cmd != "animation" && command.cmd != "power" {
		return fmt.Errorf("unsupported command: %s", command.cmd)
	}
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return err
	}
	if command.cmd == "backup" {
		return engine.SaveBackup(command.path, profile)
	}
	if command.cmd == "animation" {
		observation, err := profile.ObserveAnimation()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(observation)
	}
	if command.cmd == "power" {
		settings, err := profile.PowerSettings()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(settings)
	}
	status, err := profile.Status()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(status)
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
	if command.cmd == "sleep" || command.cmd == "debounce" {
		message = "Requested setting confirmed in the profile; its effect was not checked."
	}
	_, err := fmt.Fprintln(out, message)
	return err
}
