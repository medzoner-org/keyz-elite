package evdevremap

import (
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"testing"
	"unsafe"
)

// TestIoctlLayout pins the structures and request numbers to the Linux
// uapi. Both supported targets, linux/amd64 and linux/arm64, are
// little-endian with natural alignment, so the offsets asserted here hold
// on both; openTransport refuses any other architecture.
func TestIoctlLayout(t *testing.T) {
	if unsafe.Sizeof(inputKeymapEntry{}) != 40 {
		t.Fatalf("inputKeymapEntry size = %d; want 40", unsafe.Sizeof(inputKeymapEntry{}))
	}
	if got := unsafe.Offsetof(inputKeymapEntry{}.keycode); got != 4 {
		t.Fatalf("keycode offset = %d; want 4", got)
	}
	if got := unsafe.Offsetof(inputKeymapEntry{}.scancode); got != 8 {
		t.Fatalf("scancode offset = %d; want 8", got)
	}
	if unsafe.Sizeof(inputID{}) != 8 {
		t.Fatalf("input_id size = %d; want 8", unsafe.Sizeof(inputID{}))
	}

	// _IOR/_IOW('E', ...) numbers from linux/input.h on both architectures.
	if evioCGID != 0x80084502 {
		t.Fatalf("EVIOCGID = %#x; want 0x80084502", evioCGID)
	}
	if evioCGKeyCodeV2 != 0x80284504 {
		t.Fatalf("EVIOCGKEYCODE_V2 = %#x; want 0x80284504", evioCGKeyCodeV2)
	}
	if evioCSKeyCodeV2 != 0x40284504 {
		t.Fatalf("EVIOCSKEYCODE_V2 = %#x; want 0x40284504", evioCSKeyCodeV2)
	}
}

func TestLookupEntryAddressesTheCapsLockScancode(t *testing.T) {
	entry := lookupEntry(capsScan)
	if entry.flags != 0 || entry.len != 4 || entry.index != 0 {
		t.Fatalf("entry header = flags %d, len %d, index %d; want 0, 4, 0", entry.flags, entry.len, entry.index)
	}
	// Machine-endian scancode: 0x00070039 as little-endian bytes.
	if got := binary.LittleEndian.Uint32(entry.scancode[:4]); got != uint32(capsScan) {
		t.Fatalf("scancode = %#x; want %#x", got, uint32(capsScan))
	}
	if entry.keycode != 0 {
		t.Fatalf("lookup entry carries keycode %d; want none", entry.keycode)
	}
}

func TestOpenRefusesNonCharacterNode(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "node")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := (linuxKernel{}).open(file.Name(), "13:1", inspectionOnly); err == nil || !strings.Contains(err.Error(), "character device") {
		t.Fatalf("open of a regular file = %v; want a character device refusal", err)
	}
}

func TestOpenRefusesUnexpectedDeviceNumber(t *testing.T) {
	if _, err := (linuxKernel{}).open("/dev/null", "13:1", inspectionOnly); !errors.Is(err, ErrIdentity) {
		t.Fatalf("open error = %v; want mismatched device identity", err)
	}
}
