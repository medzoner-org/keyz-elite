package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/hidraw"
	"keyz-elite-400/internal/keyz"
)

type readOnlySession struct {
	last            keyz.Report
	invalidIdentity bool
	closed          bool
	reads           int
	connection      hidraw.Connection
}

func (s *readOnlySession) Connection() hidraw.Connection { return s.connection }

func (s *readOnlySession) Send(_ context.Context, report keyz.Report) error {
	if report != keyz.IdentityQuery().Report() && report != keyz.ProfileQuery().Report() {
		return fmt.Errorf("unexpected request: %02x", report[1])
	}
	s.last = report
	return nil
}

func (s *readOnlySession) Receive(_ context.Context) ([]byte, error) {
	if s.last == keyz.IdentityQuery().Report() {
		if s.invalidIdentity {
			return []byte{9}, nil
		}
		return []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"), nil
	}
	s.reads++
	p := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
	return append(append([]byte(nil), s.last[:8]...), p[:]...), nil
}

func (s *readOnlySession) Close() error {
	s.closed = true
	return nil
}

func TestReadStatus(t *testing.T) {
	s := &readOnlySession{}
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open: func(ctx context.Context, path string) (keyboardSession, error) {
			if _, ok := ctx.Deadline(); !ok || path != "/dev/hidraw7" {
				t.Fatal("session has no deadline or wrong node")
			}
			return s, nil
		},
	}
	got, err := k.ReadStatus()
	want := KeyboardState{Connected: true, Status: keyz.Status{Effect: 11, Name: "neon-stream", Brightness: 100}}
	if err != nil || got != want || s.reads != 2 || !s.closed {
		t.Fatalf("state %v, error %v, reads %d, closed %t", got, err, s.reads, s.closed)
	}
	s = &readOnlySession{invalidIdentity: true}
	if got, err := k.ReadStatus(); err == nil || got.Connected || !s.closed || s.reads != 0 {
		t.Fatalf("invalid identity: state %v, error %v, reads %d, closed %t", got, err, s.reads, s.closed)
	}
}

func TestReadStatusDoesNotOpenWithZeroOrMultipleDevices(t *testing.T) {
	k := &Keyboard{open: func(context.Context, string) (keyboardSession, error) {
		t.Fatal("a node was opened without a single candidate")
		return nil, nil
	}}
	k.discover = func() ([]string, error) { return nil, nil }
	if got, err := k.ReadStatus(); err != nil || got.Connected {
		t.Fatalf("no keyboard: state %v, error %v", got, err)
	}
	k.discover = func() ([]string, error) { return []string{"/dev/hidraw6", "/dev/hidraw7"}, nil }
	if got, err := k.ReadStatus(); err == nil || got.Connected {
		t.Fatalf("multiple candidates: state %v, error %v", got, err)
	}
}

func TestReadStatusReportsPermissionError(t *testing.T) {
	k := &Keyboard{
		discover: func() ([]string, error) { return []string{"/dev/hidraw7"}, nil },
		open:     func(context.Context, string) (keyboardSession, error) { return nil, os.ErrPermission },
	}
	if got, err := k.ReadStatus(); !errors.Is(err, os.ErrPermission) || got.Connected {
		t.Fatalf("access denied: state %v, error %v", got, err)
	}
}

func TestReadStatusCanBeDisabled(t *testing.T) {
	for _, mode := range []string{"off", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, mode)
			// No device opener is installed: the guard must fire first.
			if _, err := (&Keyboard{}).ReadStatus(); !errors.Is(err, hidpolicy.ErrDisabled) {
				t.Fatalf("HID access not gated: %v", err)
			}
		})
	}
}
