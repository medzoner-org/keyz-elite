package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

const usage = "Usage: keyz discover | diagnose | identify | status | receiver-status | receiver-diagnose | remap-preflight | remap-recovery-status | animation | effects | backup PATH | " +
	"restore PATH | brightness PERCENTAGE BACKUP | effect NAME BACKUP | " +
	"power | debounce 1-5 BACKUP | " +
	"preview NAME BACKUP | preview-speed TIER BACKUP | preview-colorful on|off BACKUP\n" + profileUsage + "\n" + inputPlanUsage + "\n" + macroUsage + "\n" + keysUsage + "\n" + gamesUsage + "\nUsage: keyz version"

const (
	// keysBudget covers slow flash writes and their verification.
	keysBudget = 10*time.Second + engine.RetryBudget
	// previewBudget covers the five second preview plus reads, write and
	// restoration, which run under the same context.
	previewBudget = 15*time.Second + engine.RetryBudget
	// Receiver status allows 2s for identification then 5s per profile.
	receiverBudget = 15 * time.Second
	// The diagnosis makes twelve reads of at most 5s, with short pauses. This
	// deadline cannot interrupt a synchronous HID write which has started.
	receiverDiagnoseBudget = 65 * time.Second
)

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
	return runKeyboard(ctx, command, out)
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
