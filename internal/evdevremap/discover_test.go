package evdevremap

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const (
	// keyBitmap holds only Caps Lock (58) and F5 (63): bit 58 and bit 63
	// of word zero, printed as one hexadecimal word.
	keyBitmap = "8400000000000000"
	// controlBitmap holds keys 14 and 15 only, like a system-control node.
	controlBitmap = "c000"
)

func usbHost(t *testing.T, path, vendor, product string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"idVendor": vendor, "idProduct": product} {
		if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func inputDevice(t *testing.T, path, bitmap string) {
	t.Helper()
	capabilities := filepath.Join(path, "capabilities")
	if err := os.MkdirAll(capabilities, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(capabilities, "key"), []byte(bitmap), 0o600); err != nil {
		t.Fatal(err)
	}
}

func evNode(t *testing.T, sysRoot, name, inputDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(sysRoot, name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inputDir, filepath.Join(sysRoot, name, "device")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sysRoot, name, "dev"), []byte(fmt.Sprintf("13:%s\n", name[len("event"):])), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverPairSelectsVerifiedKeyboards(t *testing.T) {
	sysRoot := t.TempDir()
	base := t.TempDir()
	usb := filepath.Join(base, "usb1-13")
	usbHost(t, usb, "258a", "019d")

	// The pair spans two USB interfaces of the same parent, as on the
	// tested wired KEYZ; the second bitmap keeps a zero high word to prove
	// word indexing.
	first := filepath.Join(usb, "1-13:1.0", "hid1", "input1")
	second := filepath.Join(usb, "1-13:1.1", "hid2", "input2")
	inputDevice(t, first, keyBitmap)
	inputDevice(t, second, "0 "+keyBitmap)
	evNode(t, sysRoot, "event1", first)
	evNode(t, sysRoot, "event2", second)

	// A system-control node of the same instance is not a keyboard pair.
	control := filepath.Join(usb, "1-13:1.1", "hid2", "input3")
	inputDevice(t, control, controlBitmap)
	evNode(t, sysRoot, "event3", control)

	// Another product and a non-USB device are ignored.
	foreign := filepath.Join(base, "usb1-14")
	usbHost(t, foreign, "258a", "0150")
	foreignInput := filepath.Join(foreign, "input4")
	inputDevice(t, foreignInput, keyBitmap)
	evNode(t, sysRoot, "event4", foreignInput)
	virtual := filepath.Join(base, "virtual", "input5")
	inputDevice(t, virtual, keyBitmap)
	evNode(t, sysRoot, "event5", virtual)

	pair, err := discoverPair(t.Context(), sysRoot)
	if err != nil {
		t.Fatal(err)
	}
	if pair[0].name != "event1" || pair[1].name != "event2" {
		t.Fatalf("pair = %s, %s; want event1, event2", pair[0].name, pair[1].name)
	}
	realUSB, err := filepath.EvalSymlinks(usb)
	if err != nil {
		t.Fatal(err)
	}
	if pair[0].usbParent != realUSB || pair[1].usbParent != realUSB {
		t.Fatalf("usb parent = %q, %q; want %q", pair[0].usbParent, pair[1].usbParent, realUSB)
	}
	nodes, err := preflightNodes(t.Context(), sysRoot)
	if err != nil || nodes[0] != "event1" || nodes[1] != "event2" {
		t.Fatalf("preflight = %v, %v; want event1, event2", nodes, err)
	}
}

func TestDiscoverPairRefusesForeignAndAmbiguousSets(t *testing.T) {
	tests := []struct {
		name  string
		build func(t *testing.T, sysRoot, base string)
	}{
		{
			name: "foreign product only",
			build: func(t *testing.T, sysRoot, base string) {
				usb := filepath.Join(base, "usb1-13")
				usbHost(t, usb, "258a", "0150")
				input := filepath.Join(usb, "input1")
				inputDevice(t, input, keyBitmap)
				evNode(t, sysRoot, "event1", input)
			},
		},
		{
			name: "single keyboard node",
			build: func(t *testing.T, sysRoot, base string) {
				usb := filepath.Join(base, "usb1-13")
				usbHost(t, usb, "258a", "019d")
				for i, bitmap := range []string{keyBitmap, controlBitmap} {
					input := filepath.Join(usb, fmt.Sprintf("input%d", i))
					inputDevice(t, input, bitmap)
					evNode(t, sysRoot, fmt.Sprintf("event%d", i), input)
				}
			},
		},
		{
			name: "two keyz instances",
			build: func(t *testing.T, sysRoot, base string) {
				for i, host := range []string{"usb1-13", "usb1-14"} {
					usb := filepath.Join(base, host)
					usbHost(t, usb, "258a", "019d")
					input := filepath.Join(usb, "input1")
					inputDevice(t, input, keyBitmap)
					evNode(t, sysRoot, fmt.Sprintf("event%d", i), input)
				}
			},
		},
		{
			name: "three keyboards on one parent",
			build: func(t *testing.T, sysRoot, base string) {
				usb := filepath.Join(base, "usb1-13")
				usbHost(t, usb, "258a", "019d")
				for i := range 3 {
					input := filepath.Join(usb, fmt.Sprintf("input%d", i))
					inputDevice(t, input, keyBitmap)
					evNode(t, sysRoot, fmt.Sprintf("event%d", i), input)
				}
			},
		},
		{
			name: "dangling node plus one keyboard",
			build: func(t *testing.T, sysRoot, base string) {
				usb := filepath.Join(base, "usb1-13")
				usbHost(t, usb, "258a", "019d")
				input := filepath.Join(usb, "input1")
				inputDevice(t, input, keyBitmap)
				evNode(t, sysRoot, "event1", input)
				if err := os.MkdirAll(filepath.Join(sysRoot, "event2"), 0o700); err != nil {
					t.Fatal(err)
				}
				missing := filepath.Join(base, "gone", "input2")
				if err := os.Symlink(missing, filepath.Join(sysRoot, "event2", "device")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "no node at all",
			build: func(t *testing.T, sysRoot, base string) {
				_ = sysRoot
				_ = base
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sysRoot := t.TempDir()
			test.build(t, sysRoot, t.TempDir())
			if _, err := discoverPair(t.Context(), sysRoot); !errors.Is(err, ErrPair) {
				t.Fatalf("discoverPair error = %v; want ErrPair", err)
			}
		})
	}
}
