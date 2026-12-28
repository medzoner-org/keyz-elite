package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/gamelight"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/statedir"
)

const gamesUsage = "Usage: keyz games running | games watch FILE"

func gamesCommand(ctx context.Context, args []string, out io.Writer) error {
	running := func() ([]gamelight.AppID, error) { return gamelight.Running("/proc") }
	if slices.Equal(args, []string{"running"}) {
		games, err := running()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(games)
	}
	if len(args) != 2 || args[0] != "watch" || !usablePath(args[1]) {
		return errors.New(gamesUsage)
	}
	rules, err := gamelight.Load(args[1])
	if err != nil {
		return err
	}
	if err := hidpolicy.Check(hidpolicy.Write); err != nil {
		return err
	}
	dir, _, err := statedir.Open()
	if err != nil {
		return err
	}
	watcher := gamelight.Watcher{
		Rules: rules, Load: func() (gamelight.Rules, error) { return gamelight.Load(args[1]) },
		Dir: dir, Running: running, Log: out,
		Keyboard: func(ctx context.Context, use func(engine.Transport) error) error {
			return withKeyboard(ctx, hidpolicy.Write, use)
		},
	}
	return watcher.Run(ctx)
}
