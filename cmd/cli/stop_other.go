//go:build !darwin

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// untilStopped cancels the context on a stop signal, so that a preview can still
// restore the lighting.
func untilStopped(ctx context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}
