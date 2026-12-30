package main

import "context"

// untilStopped leaves the signals to the system: IOKit requests ignore ctx, and nothing
// has to be restored since this build only reads the keyboard.
func untilStopped(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(ctx)
}
