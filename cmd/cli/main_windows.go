package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"keyz-elite-400/internal/buildinfo"
	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
)

const usage = "Usage: keyz version | discover | identify | status | animation | power\n" +
	"This Windows build is experimental and only reads the keyboard."

func main() { os.Exit(execute()) }

func execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, ioBudget)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "--help", "-h":
		_, err := fmt.Fprintln(out, usage)
		return err
	case "version", "--version":
		_, err := fmt.Fprintln(out, "keyz", buildinfo.Read())
		return err
	case "discover", "identify", "status", "animation", "power":
	default:
		return errors.New(usage)
	}
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return err
	}
	paths, err := discover()
	if err != nil {
		return err
	}
	if args[0] == "discover" {
		return writePaths(paths, out)
	}
	path, err := onlyKeyboard(paths)
	if err != nil {
		return err
	}
	return withDevice(ctx, path, func(device engine.Transport) error {
		return readKeyboard(ctx, device, args[0], out)
	})
}
