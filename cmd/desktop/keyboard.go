package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/hidraw"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/receiver"
)

const keyboardReadBudget = 3*time.Second + engine.RetryBudget

// Keyboard publishes status and guarded lighting operations to Wails.
// Reports and backup paths are never accepted from the webview.
type Keyboard struct {
	discover     func() ([]string, error)
	open         func(context.Context, string) (keyboardSession, error)
	recovery     func() (string, error)
	drawings     func() (*os.Root, error)
	readReceiver func(context.Context) (keyz.Status, error)
	receiverRead sync.Mutex

	mu            sync.Mutex
	closing       bool
	operationDone chan struct{}
	cancelActive  context.CancelFunc
	operation     desktopOperation
	applied       appliedLighting
}

type keyboardSession interface {
	engine.Transport
	Connection() hidraw.Connection
	Close() error
}

type KeyboardState struct {
	Connected bool        `json:"connected"`
	Status    keyz.Status `json:"status,omitzero"`
}

func newKeyboard() *Keyboard {
	return &Keyboard{
		discover: hidraw.Discover,
		open: func(ctx context.Context, path string) (keyboardSession, error) {
			return hidraw.Open(ctx, path)
		},
		recovery: recoveryPath, drawings: stateRoot, readReceiver: receiver.ReadStatus,
	}
}

// ReadStatus detects one wired KEYZ and reads a verified, stable RGB status.
func (k *Keyboard) ReadStatus() (state KeyboardState, err error) {
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return KeyboardState{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyboardReadBudget)
	defer cancel()
	path, err := k.keyboardPath()
	if err != nil {
		return KeyboardState{}, err
	}
	if path == "" {
		return KeyboardState{}, nil
	}
	device, err := k.open(ctx, path)
	if err != nil {
		return KeyboardState{}, err
	}
	defer func() { err = errors.Join(err, device.Close()) }()
	profile, err := engine.ReadProfile(ctx, device)
	if err != nil {
		return KeyboardState{}, err
	}
	status, err := profile.Status()
	if err != nil {
		return KeyboardState{}, err
	}
	return KeyboardState{Connected: true, Status: status}, nil
}

func (k *Keyboard) keyboardPath() (string, error) {
	paths, err := k.discover()
	if err != nil || len(paths) == 0 {
		return "", err
	}
	if len(paths) != 1 {
		return "", fmt.Errorf("%d candidate interfaces; connect only one KEYZ over USB", len(paths))
	}
	return paths[0], nil
}
