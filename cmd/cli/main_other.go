//go:build windows || darwin

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

// budget leaves room for a slow write after retried reads: running out of time then
// rolls the write back.
const budget = 30 * time.Second

const usage = "Usage: keyz version | discover | identify | status | animation | power | effects | backup PATH | " +
	"restore PATH | brightness PERCENTAGE BACKUP | effect NAME BACKUP\n" + keysUsage + "\n" +
	"This build is experimental."

// commands are the ones which only concern the lighting.
var commands = []string{
	"discover", "identify", "status", "animation", "power", "effects",
	"backup", "restore", "brightness", "effect",
}

func main() { os.Exit(execute()) }

func execute() int {
	ctx, stop := untilStopped(context.Background())
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		_, err := fmt.Fprintln(out, "keyz", buildinfo.Read())
		return err
	}
	if args[0] == "keys" {
		return keysCommand(ctx, args[1:], out)
	}
	if !slices.Contains(commands, args[0]) {
		return errors.New(usage)
	}
	command, err := validateArgs(args)
	if err != nil {
		return err
	}
	if command.cmd == "effects" {
		return json.NewEncoder(out).Encode(keyz.Effects())
	}
	if err := hidpolicy.Check(hardwareAccess(command.cmd)); err != nil {
		return err
	}
	return runKeyboard(ctx, command, out)
}
