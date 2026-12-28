package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"keyz-elite-400/internal/keyz"
)

// stallingDevice reports the chosen transfers, counted from one, as timed out,
// like the kernel: after five seconds, whatever the context.
type stallingDevice struct {
	fakeDevice
	sends, receives         int
	stallSend, stallReceive func(int) bool
	onStall                 func(int)
}

func (d *stallingDevice) stall() error {
	time.Sleep(5 * time.Second)
	if d.onStall != nil {
		d.onStall(d.sends)
	}
	return syscall.ETIMEDOUT
}

func (d *stallingDevice) Send(ctx context.Context, report keyz.Report) error {
	d.sends++
	if d.stallSend == nil || !d.stallSend(d.sends) {
		return d.fakeDevice.Send(ctx, report)
	}
	if report[1] == writeOp {
		d.writes = append(d.writes, keyz.Profile(report[8:136]))
	}
	return d.stall()
}

func (d *stallingDevice) Receive(ctx context.Context) ([]byte, error) {
	d.receives++
	if d.stallReceive == nil || !d.stallReceive(d.receives) {
		return d.fakeDevice.Receive(ctx)
	}
	return nil, d.stall()
}

func newStallingDevice(profiles ...keyz.Profile) *stallingDevice {
	return &stallingDevice{fakeDevice: fakeDevice{
		identity: []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"),
		profiles: profiles,
	}}
}

func at(numbers ...int) func(int) bool {
	return func(n int) bool { return slices.Contains(numbers, n) }
}

func TestReadSurvivesTwoTimeouts(t *testing.T) {
	baseline, _ := fixture()
	for name, stall := range map[string]func(*stallingDevice){
		"send":    func(d *stallingDevice) { d.stallSend = at(1, 2) },
		"receive": func(d *stallingDevice) { d.stallReceive = at(1, 2) },
		"apart":   func(d *stallingDevice) { d.stallSend, d.stallReceive = at(1), at(2) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second+RetryBudget)
				defer cancel()
				device := newStallingDevice(baseline, baseline)
				stall(device)
				if got, err := ReadProfile(ctx, device); err != nil || got != baseline {
					t.Fatalf("read not repeated: %v", err)
				}
			})
		})
	}
}

func TestReadStopsRetrying(t *testing.T) {
	always := func(int) bool { return true }
	t.Run("attempts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			device := newStallingDevice()
			device.stallSend = always
			if err := Identify(t.Context(), device); !errors.Is(err, syscall.ETIMEDOUT) || device.sends != 3 {
				t.Fatalf("%d sends, %v", device.sends, err)
			}
		})
	})
	for last := 1; last <= 3; last++ {
		t.Run(fmt.Sprintf("cancelled during send %d", last), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				device := newStallingDevice()
				device.stallSend = always
				device.onStall = func(send int) {
					if send == last {
						cancel()
					}
				}
				err := Identify(ctx, device)
				if !errors.Is(err, context.Canceled) || !errors.Is(err, syscall.ETIMEDOUT) || device.sends != last {
					t.Fatalf("%d sends, %v", device.sends, err)
				}
			})
		})
	}
	t.Run("other error", func(t *testing.T) {
		unplugged := errors.New("device disconnected")
		device := newStallingDevice()
		device.readErr = unplugged
		if _, err := read(t.Context(), device); !errors.Is(err, unplugged) || device.sends != 1 {
			t.Fatalf("%d sends, %v", device.sends, err)
		}
	})
}

// Each write sequence starts with one identification and two profile reads, so
// the fourth transfer sent is the write and the fifth its first verification.
func TestTimeoutsAroundOneWrite(t *testing.T) {
	baseline, _ := fixture()
	target := baseline
	target[78] = 16
	for _, tc := range []struct {
		name     string
		stall    func(int) bool
		profiles []keyz.Profile
		writes   []keyz.Profile
		want     error
		failure  bool
	}{
		{"verification repeated", at(5, 6), []keyz.Profile{baseline, baseline, target, target}, []keyz.Profile{target}, nil, false},
		{"write not repeated", at(4), []keyz.Profile{baseline, baseline, baseline, baseline, baseline, baseline}, []keyz.Profile{target}, syscall.ETIMEDOUT, true},
		// A reply prepared before the write must not confirm it.
		{"late replies", at(5), []keyz.Profile{baseline, baseline, baseline, baseline, target, target, baseline, baseline}, []keyz.Profile{target, baseline}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "backup.json")
			if err := SaveBackup(path, baseline); err != nil {
				t.Fatal(err)
			}
			change, err := keyz.BrightnessChange(80)
			if err != nil {
				t.Fatal(err)
			}
			synctest.Test(t, func(t *testing.T) {
				device := newStallingDevice(tc.profiles...)
				device.stallSend = tc.stall
				err := ApplyLighting(t.Context(), device, path, change)
				if (err != nil) != tc.failure || (tc.want != nil && !errors.Is(err, tc.want)) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
				if !slices.Equal(device.writes, tc.writes) || len(device.profiles) != 0 {
					t.Fatalf("%d writes, %d replies left", len(device.writes), len(device.profiles))
				}
			})
		})
	}
}
