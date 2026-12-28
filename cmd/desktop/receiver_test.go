package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/receiver"
)

func TestReadReceiverStatus(t *testing.T) {
	want := keyz.Status{Effect: 11, Name: "neon-stream", Brightness: 100}
	for _, tt := range []struct {
		name, mode string
		err        error
		calls      int
		connected  bool
		wantErr    bool
	}{
		{name: "disabled", mode: "off", wantErr: true},
		{name: "read-only", mode: "read-only", calls: 1, connected: true},
		{name: "absent", mode: "read-only", err: receiver.ErrAbsent, calls: 1},
		{name: "private error", mode: "read-only", err: errors.New("/dev/private"), calls: 1, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, tt.mode)
			calls := 0
			k := &Keyboard{readReceiver: func(ctx context.Context) (keyz.Status, error) {
				calls++
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("receiver read has no deadline")
				}
				return want, tt.err
			}}
			got, err := k.ReadReceiverStatus()
			if (err != nil) != tt.wantErr || calls != tt.calls || got.Connected != tt.connected ||
				(got.Connected && got.Status != want) {
				t.Fatalf("status: %+v, calls: %d, error: %v", got, calls, err)
			}
			if err != nil && strings.Contains(err.Error(), "/dev/") {
				t.Fatal("device path exposed")
			}
		})
	}
}
