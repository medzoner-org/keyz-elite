package evdevremap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/inputplan"
)

// inputKeymapEntry mirrors struct input_keymap_entry from linux/input.h.
// Its layout is identical on linux/amd64 and linux/arm64: both are
// little-endian 64-bit targets with natural alignment, so the structure is
// 40 bytes with the scancode buffer at offset 8 and the keymap requests
// below match the kernel's _IOR/_IOW numbers on both.
type inputKeymapEntry struct {
	flags    uint8
	len      uint8
	index    uint16
	keycode  uint32
	scancode [32]byte
}

// inputID mirrors struct input_id from linux/input.h (8 bytes, same
// layout on amd64 and arm64).
type inputID struct {
	bustype uint16
	vendor  uint16
	product uint16
	version uint16
}

const (
	iocRead     = 2
	iocWrite    = 1
	evType      = 'E'
	keymapSize  = unsafe.Sizeof(inputKeymapEntry{})
	inputIDSize = unsafe.Sizeof(inputID{})

	// From linux/input.h: EVIOCGID, EVIOCGKEYCODE_V2, EVIOCSKEYCODE_V2.
	evioCGID        = iocRead<<30 | inputIDSize<<16 | evType<<8 | 0x02
	evioCGKeyCodeV2 = iocRead<<30 | keymapSize<<16 | evType<<8 | 0x04
	evioCSKeyCodeV2 = iocWrite<<30 | keymapSize<<16 | evType<<8 | 0x04
)

type nodeAccess uint8

const (
	inspectionOnly nodeAccess = iota
	remapAccess
)

// kernel abstracts the kernel-facing operations so tests can fake sysfs
// and ioctls without hardware. It deliberately exposes no event read and
// no node write: this package cannot capture or inject input.
type kernel interface {
	open(path string, expected deviceNumber, access nodeAccess) (int, error)
	close(fd int) error
	ioctl(fd int, req uintptr, data unsafe.Pointer) (int, error)
}

type linuxKernel struct{}

func (linuxKernel) open(path string, expected deviceNumber, access nodeAccess) (int, error) {
	mode := unix.O_RDONLY
	if access == remapAccess {
		mode = unix.O_RDWR
	}
	fd, err := unix.Open(path, mode|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return -1, fmt.Errorf("evdev open %s: %w", filepath.Base(path), err)
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return -1, errors.Join(fmt.Errorf("evdev stat %s: %w", filepath.Base(path), err), unix.Close(fd))
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFCHR {
		return -1, errors.Join(errors.New("evdev node is not a character device"), unix.Close(fd))
	}
	if deviceNumber(fmt.Sprintf("%d:%d", unix.Major(stat.Rdev), unix.Minor(stat.Rdev))) != expected {
		return -1, errors.Join(fmt.Errorf("evdev device number mismatch: %w", ErrIdentity), unix.Close(fd))
	}
	return fd, nil
}

func (linuxKernel) close(fd int) error { return unix.Close(fd) }

// ioctl runs to completion once started: the kernel owns its duration.
// Callers check the context before and after, not during.
func (linuxKernel) ioctl(fd int, req uintptr, data unsafe.Pointer) (int, error) {
	n, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(data))
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}

// lookupEntry addresses the Caps Lock scancode by scancode, not by index.
// The kernel stores the scancode in machine-endian form; amd64 and arm64
// are both little-endian, and the length is the four bytes the HID driver
// compares.
func lookupEntry(scan inputplan.ScanCode) inputKeymapEntry {
	var entry inputKeymapEntry
	entry.len = 4
	binary.LittleEndian.PutUint32(entry.scancode[:4], uint32(scan))
	return entry
}

func getKeycode(k kernel, fd int, scan inputplan.ScanCode) (inputplan.KeyCode, error) {
	entry := lookupEntry(scan)
	if _, err := k.ioctl(fd, evioCGKeyCodeV2, unsafe.Pointer(&entry)); err != nil {
		return 0, tableError("EVIOCGKEYCODE_V2", err)
	}
	code := inputplan.KeyCode(entry.keycode)
	if uint32(code) != entry.keycode {
		return 0, fmt.Errorf("EVIOCGKEYCODE_V2: keycode %#x: %w", entry.keycode, ErrScope)
	}
	return code, nil
}

func setKeycode(k kernel, fd int, scan inputplan.ScanCode, code inputplan.KeyCode) error {
	entry := lookupEntry(scan)
	entry.keycode = uint32(code)
	if _, err := k.ioctl(fd, evioCSKeyCodeV2, unsafe.Pointer(&entry)); err != nil {
		return tableError("EVIOCSKEYCODE_V2", err)
	}
	return nil
}

// tableError keeps a disconnect that races the sysfs check distinguishable
// from a refused write.
func tableError(op string, err error) error {
	if errors.Is(err, unix.ENODEV) || errors.Is(err, unix.ENXIO) {
		return fmt.Errorf("%s: %w: %w", op, ErrDisconnected, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// openIdentity confirms the opened descriptor against the kernel before
// any table ioctl is issued.
func openIdentity(k kernel, fd int) error {
	var id inputID
	if _, err := k.ioctl(fd, evioCGID, unsafe.Pointer(&id)); err != nil {
		return fmt.Errorf("kernel identity: %w", err)
	}
	if id.bustype != busUSB || id.vendor != vendorID || id.product != productID {
		return ErrIdentity
	}
	return nil
}

// currentInstance resolves the sysfs instance path of an evdev node. It
// fails once the node is gone; a changed path means another instance.
func currentInstance(sysRoot, name string) (string, error) {
	return filepath.EvalSymlinks(filepath.Join(sysRoot, name, "device"))
}
