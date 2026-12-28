package main

import (
	"context"
	"errors"
	"log"
	"time"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/receiver"
)

const receiverReadBudget = 15 * time.Second

// ReadReceiverStatus explicitly reads only the 2.4 GHz receiver, with no
// fallback to USB and no settings writes.
func (k *Keyboard) ReadReceiverStatus() (KeyboardState, error) {
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return KeyboardState{}, err
	}
	if !k.receiverRead.TryLock() {
		return KeyboardState{}, errors.New("receiver status read already in progress")
	}
	defer k.receiverRead.Unlock()
	if k.readReceiver == nil {
		return KeyboardState{}, errors.New("receiver reader unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), receiverReadBudget)
	defer cancel()
	status, err := k.readReceiver(ctx)
	if errors.Is(err, receiver.ErrAbsent) {
		return KeyboardState{}, nil
	}
	if err != nil {
		log.Print("receiver status: read not confirmed")
		return KeyboardState{}, errors.New("receiver read failed; check the paired dongle and its hidraw permissions")
	}
	return KeyboardState{Connected: true, Status: status}, nil
}
