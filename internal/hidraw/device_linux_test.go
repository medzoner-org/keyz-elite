package hidraw

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

func TestDiscoverMatchesOnlyWiredVendorInterface(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "class")
	specs := []struct{ node, number, event, descriptor string }{
		{"hidraw1", "01", "HID_ID=0003:0000258A:0000019D", vendorCollection},
		{"hidraw2", "00", "HID_ID=0003:0000258A:0000019D", vendorCollection},
		{"hidraw3", "01", "HID_ID=0003:0000258A:00000150", vendorCollection},
		{"hidraw4", "01", "HID_ID=0003:0000258A:0000019D", "different"},
	}
	for _, spec := range specs {
		usb := filepath.Join(dir, spec.node)
		hid := filepath.Join(usb, "hid")
		entry := filepath.Join(root, spec.node)
		for _, path := range []string{hid, entry} {
			if err := os.MkdirAll(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		for path, content := range map[string]string{
			filepath.Join(usb, "bInterfaceNumber"):  spec.number + "\n",
			filepath.Join(hid, "uevent"):            spec.event + "\nHID_NAME=Keyboard\n",
			filepath.Join(hid, "report_descriptor"): spec.descriptor,
		} {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(hid, filepath.Join(entry, "device")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "hidraw5"), 0o700); err != nil {
		t.Fatal(err)
	}
	paths, err := discover(root)
	if err != nil || !slices.Equal(paths, []string{"/dev/hidraw1"}) {
		t.Fatalf("discover: %v, %v", paths, err)
	}
}

func TestLockIsExclusiveUntilClose(t *testing.T) {
	first, err := os.CreateTemp(t.TempDir(), "hidraw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	second, err := os.OpenFile(first.Name(), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := lock(first); err != nil {
		t.Fatal(err)
	}
	if err := lock(second); !errors.Is(err, unix.EWOULDBLOCK) {
		t.Fatalf("competing client: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock(second); err != nil {
		t.Fatalf("lock after close: %v", err)
	}
}
