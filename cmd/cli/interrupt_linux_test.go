package main

import (
	"context"
	"io"
	"syscall"
	"testing"
	"time"

	"keyz-elite-400/internal/keyz"
)

// stoppedKEYZ receives SIGTERM as soon as the preview is written.
type stoppedKEYZ struct{ fakeKEYZ }

func (d *stoppedKEYZ) Send(ctx context.Context, report keyz.Report) error {
	before := d.writes
	err := d.fakeKEYZ.Send(ctx, report)
	if before == 0 && d.writes == 1 {
		return syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
	}
	return err
}

func TestSIGTERMDuringPreviewRestoresTheLighting(t *testing.T) {
	baseline := baselineProfile()
	device := &stoppedKEYZ{fakeKEYZ{profile: baseline}}
	command, err := validateArgs([]string{"preview", "static", saveFixture(t, baseline)})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := untilStopped(t.Context())
	defer stop()
	started := time.Now()
	err = operate(ctx, device, command, io.Discard)
	if ctx.Err() == nil || time.Since(started) >= 5*time.Second {
		t.Fatalf("preview not interrupted: %v", err)
	}
	if device.profile != baseline || device.writes != 2 {
		t.Fatalf("lighting not restored after %d writes: %v", device.writes, err)
	}
}

func TestSameBrightnessWritesNothing(t *testing.T) {
	baseline := baselineProfile()
	status, err := baseline.Status()
	if err != nil {
		t.Fatal(err)
	}
	change, err := keyz.BrightnessChange(status.Brightness)
	if err != nil {
		t.Fatal(err)
	}
	device := &fakeKEYZ{profile: baseline}
	command := spec{cmd: "brightness", path: saveFixture(t, baseline), change: change}
	if err := operate(t.Context(), device, command, io.Discard); err != nil || device.writes != 0 || device.profile != baseline {
		t.Fatalf("%v, %d writes", err, device.writes)
	}
}
