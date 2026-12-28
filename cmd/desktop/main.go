package main

import (
	"context"
	_ "embed"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"keyz-elite-400/frontend"
)

// icon is a rendering of packaging/keyz-elite-400.svg, for desktops which show the
// icon of the window rather than the one of the launcher.
//
//go:embed icon.png
var icon []byte

func main() {
	if err := runDesktop(); err != nil {
		log.Fatalf("starting the configurator: %v", err)
	}
}

func runDesktop() error {
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	appDone := make(chan struct{})
	defer close(appDone)
	keyboard := newKeyboard()
	extra := newFeatures()
	return wails.Run(&options.App{
		Title:     "KEYZ Elite 400",
		Width:     1200,
		Height:    760,
		MinWidth:  480,
		MinHeight: 420,
		// The policy is the Wails default, which any other option here would replace.
		Linux:       &linux.Options{Icon: icon, WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		AssetServer: &assetserver.Options{Assets: frontend.Assets},
		Bind:        bindings(keyboard, extra),
		OnStartup: func(ctx context.Context) {
			extra.startup(ctx)
			go quitOnSignal(signals, appDone, stop, keyboard, func() { runtime.Quit(ctx) })
		},
		OnBeforeClose: func(context.Context) bool {
			// Keep the window alive until a pending preview has restored
			// the original profile or reported that recovery is required.
			return keyboard.requestClose() != nil || extra.busy()
		},
	})
}

// features are the ones which depend on the system. Wails refuses to start unless
// each binding is a pointer to a struct. The interface hides what is not bound.
type features struct {
	bindings []any
	startup  func(context.Context)
	busy     func() bool
}

func bindings(keyboard *Keyboard, extra features) []any {
	return append([]any{keyboard, &InputPlanner{}, &About{}}, extra.bindings...)
}

func quitOnSignal(signals context.Context, appDone <-chan struct{}, stop context.CancelFunc, keyboard *Keyboard, quit func()) {
	select {
	case <-appDone:
		return
	case <-signals.Done():
	}
	stop() // A second signal can force exit; the recovery file remains durable.
	if pending := keyboard.requestClose(); pending != nil {
		select {
		case <-appDone:
			return
		case <-pending:
		}
	}
	select {
	case <-appDone:
		return
	default:
		quit()
	}
}
