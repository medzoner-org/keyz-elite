package receiver

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestDiscoverReceiver(t *testing.T) {
	root := t.TempDir()
	const receiverID = "HID_ID=0003:0000258A:00000150\n"
	exact := "\x06\x02\xff\x09\x02\xa1\x01\x85\x13\x15\x00\x26\xff\x00" +
		"\x75\x08\x95\x13\x09\x02\x81\x00\x09\x02\x91\x00\xc0"
	// Synthetic descriptors: the tested collection is exact, with harmless
	// short items padding it to the observed total descriptor size.
	fixture := func(name, id, iface, items string) string {
		t.Helper()
		base := filepath.Join(root, name)
		instance := filepath.Join(base, "usb-interface", "hid-instance")
		if err := os.MkdirAll(instance, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(instance, filepath.Join(base, "device")); err != nil {
			t.Fatal(err)
		}
		for path, data := range map[string]string{
			filepath.Join(instance, "uevent"):                         id,
			filepath.Join(filepath.Dir(instance), "bInterfaceNumber"): iface,
			filepath.Join(instance, "report_descriptor"):              items,
		} {
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return instance
	}
	padded := func(items string) string {
		buf := make([]byte, descriptorSize)
		copy(buf, items)
		return string(buf)
	}
	fixture("hidraw1", "HID_ID=0003:0000258A:0000019D\n", "01", padded(exact))
	fixture("hidraw2", receiverID, "00", padded(exact))
	fixture("hidraw3", receiverID, "01", exact)
	fixture("hidraw4", receiverID, "01", padded("\xa1\x01"+exact+"\xc0"))
	fixture("hidraw5", receiverID, "01", padded(exact[:len(exact)-3]+"\xb1\x00\xc0"))
	fixture("hidraw6", receiverID, "01", padded(exact+"\x85\x13"))
	fixture("hidraw9", receiverID, "01", padded(exact+"\xa1\x01\x81\x00\xc0"))
	fixture("notHidraw7", receiverID, "01", padded(exact))
	instance := fixture("hidraw7", receiverID, "01", padded(exact))
	got, err := discover(t.Context(), root)
	if err != nil || got != (candidate{node: "/dev/hidraw7", instance: instance}) {
		t.Fatalf("receiver not uniquely selected: %v, %v", got, err)
	}
	fixture("hidraw8", receiverID, "01", padded(exact))
	if _, err := discover(t.Context(), root); err == nil {
		t.Fatal("ambiguous receivers accepted")
	}
}

func TestLinuxDeviceInput(t *testing.T) {
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[0])
	defer func() {
		if fds[1] >= 0 {
			_ = unix.Close(fds[1])
		}
	}()
	dev := linuxDevice(fds[0])
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for _, invalid := range []Frame{
		{reportID, 0x07},
		{0: reportID, 1: profileOp, 2: 1, 3: 1, 19: 0x59},
	} {
		if err := dev.send(ctx, invalid); err == nil {
			t.Fatal("unauthorized output accepted")
		}
	}
	if _, err := unix.Read(fds[1], make([]byte, len(Frame{}))); !errors.Is(err, unix.EAGAIN) {
		t.Fatal("unauthorized output reached the receiver")
	}

	valid := Frame{reportID, identityOp}
	for _, tt := range []struct {
		name string
		data []byte
		want Frame
		ok   bool
	}{
		{"unrelated", []byte{1, 0xff}, Frame{}, false},
		{"short", valid[:len(valid)-1], Frame{}, false},
		{"oversized", append(valid[:], 0), Frame{}, false},
		{"vendor", valid[:], valid, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := unix.Write(fds[1], tt.data); err != nil {
				t.Fatal(err)
			}
			got, err := dev.receive(ctx)
			if got != tt.want || (err == nil) != tt.ok {
				t.Fatalf("unexpected report filtering result: %v", err)
			}
			if errors.Is(err, errUnrelatedReport) != (tt.name == "unrelated") {
				t.Fatalf("unexpected unrelated-report classification: %v", err)
			}
		})
	}

	short, stop := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer stop()
	if _, err := dev.receive(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("wait did not time out: %v", err)
	}
	if err := unix.Close(fds[1]); err != nil {
		t.Fatal(err)
	}
	fds[1] = -1
	if _, err := dev.receive(ctx); err == nil {
		t.Fatal("disconnect accepted")
	}
}

func TestLinuxDeviceReportsQueuedInput(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])
	device := linuxDevice(fds[0])
	if queued, err := device.queued(); err != nil || queued {
		t.Fatalf("empty queue: %t, %v", queued, err)
	}
	if _, err := unix.Write(fds[1], []byte{reportID}); err != nil {
		t.Fatal(err)
	}
	if queued, err := device.queued(); err != nil || !queued {
		t.Fatalf("queued report missed: %t, %v", queued, err)
	}
}
