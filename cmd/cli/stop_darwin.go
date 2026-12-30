package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// untilStopped cancels the context on the first stop signal, so that a write can still
// be rolled back. The next one ends the program: IOKit requests ignore the context.
func untilStopped(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}
