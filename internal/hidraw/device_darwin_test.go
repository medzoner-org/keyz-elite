package hidraw

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/privatefile"
)

func TestSendRefusesUnsupportedReports(t *testing.T) {
	profile, err := keyz.WriteReport(keyz.Profile{10: 1, 0x38: 0xff, 0x39: 0xff, 0x3a: 20, 126: 0x5a, 127: 0xa5})
	if err != nil {
		t.Fatal(err)
	}
	colors, err := keyz.Drawing{}.Report()
	if err != nil {
		t.Fatal(err)
	}
	// A cancelled context stops an accepted report before the missing device.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (&Device{}).Send(cancelled, keyz.Report{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("empty: %v", err)
	}
	for name, report := range map[string]keyz.Report{
		"query": keyz.ProfileQuery().Report(), "profile": profile, "colors": colors,
		"keys": keyz.FactoryKeymap().Report(), "macros": keyz.MacroBlock{}.Report(),
	} {
		if err := (&Device{}).Send(cancelled, report); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", name, err)
		}
		report[len(report)-1] ^= 1
		if err := (&Device{}).Send(cancelled, report); !errors.Is(err, ErrUnsupported) {
			t.Errorf("altered %s: %v", name, err)
		}
	}
}

func TestErrorsAreRecognized(t *testing.T) {
	for err, want := range map[ioError]error{
		notPermitted: os.ErrPermission, notPrivileged: os.ErrPermission,
		timedOut: syscall.ETIMEDOUT, usbTimedOut: syscall.ETIMEDOUT, 0xe00002bc: nil,
	} {
		for _, target := range []error{os.ErrPermission, syscall.ETIMEDOUT} {
			if errors.Is(err, target) != (target == want) {
				t.Errorf("%v taken for %v: %t", err, target, target != want)
			}
		}
	}
}

func TestOpenRefusesOtherDevices(t *testing.T) {
	if _, err := Discover(); err != nil {
		t.Fatal(err)
	}
	// 0 is no entry, 4294967296 and above are real ones which are not the keyboard.
	for _, path := range []string{"", "/dev/hidraw0", "-1", "0", "4294967296", "4294967297"} {
		if device, err := Open(context.Background(), path); err == nil {
			_ = device.Close()
			t.Errorf("%q opened", path)
		}
	}
}

func TestOnlyOneProgramAtATime(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	first, err := acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquire(); !errors.Is(err, privatefile.ErrBusy) {
		t.Errorf("second lock: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := acquire()
	if err != nil {
		t.Fatal(err)
	}
	_ = again.Close()
}
