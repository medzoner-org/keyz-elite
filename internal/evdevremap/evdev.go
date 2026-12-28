// Package evdevremap adapts the Linux evdev keymap table of the wired KEYZ
// (USB 258a:019d) to the remap engine transport described by ADR 0003.
//
// Selection is rule-based, never caller-chosen: a transport is built only
// from the two keyboard nodes of one verified USB parent whose sysfs key
// bitmap contains both Caps Lock and F5, re-checked against the kernel
// identity (EVIOCGID) and sysfs major:minor when opened, and against the
// sysfs instance path on every call. A missing pair, a second instance, a foreign vendor, a
// disconnect or an instance change are refused; an interface identity that
// is not one of the verified node names is refused, so no path can be
// selected through this API.
// During recovery, the kernel may have removed Caps Lock from the key
// bitmap. In that case the journaled names are candidates only; the boot
// and full sysfs pair identity must match before either node is opened.
//
// Scope is the Caps Lock scancode (HID usage 0x070039) mapped to either
// Caps Lock (58) or F5 (63) and back. Any other scancode, destination or
// diverged current mapping is refused. Read, Check and Write only issue
// EVIOCGKEYCODE_V2 and EVIOCSKEYCODE_V2 table ioctls on the verified file
// descriptors: no event is ever read from the node, nothing is written to
// it, and there is no capture, injection, uinput device, daemon, udev rule
// or key press anywhere in this package.
//
// Limits: Check performs no write, so a successful preflight only proves
// that the current table value and the requested code are within scope; it
// cannot prove that a later EVIOCSKEYCODE_V2 will be accepted by the kernel
// or permitted for the node owner. Each ioctl runs to completion once
// started: the context deadline bounds the calls before and after the
// kernel transition, not its duration. Closing never restores the table;
// the engine owns undo, and no crash recovery is provided here. Node access
// depends on the permissions of the verified /dev/input nodes; no privilege
// is requested. The transport assumes the engine serializes its calls and
// provides no inter-process lock. There is no exported constructor yet:
// wiring this transport into the application stays a separate decision.
package evdevremap

import (
	"context"
	"errors"
	"time"

	"keyz-elite-400/internal/inputplan"
)

const (
	busUSB    = 3
	vendorID  = 0x258a
	productID = 0x019d
	// capsScan is the source scancode of the documented remap: HID usage
	// page 0x07, usage 0x39 (Caps Lock), as the kernel reports it.
	capsScan inputplan.ScanCode = 0x70039
	// opTimeout bounds an operation whose caller supplied no deadline.
	opTimeout = 250 * time.Millisecond
	// maxUSBWalk bounds the walk from an input device to its USB parent.
	maxUSBWalk = 12
)

var (
	// ErrScope reports a scancode, destination or interface identity
	// outside the documented Caps Lock to F5 pair.
	ErrScope = errors.New("outside the Caps Lock to F5 scope")
	// ErrPair reports that sysfs does not expose exactly one verified
	// two-node KEYZ keyboard instance.
	ErrPair = errors.New("no unique verified KEYZ keyboard pair")
	// ErrIdentity reports a kernel identity that differs from the wired
	// KEYZ.
	ErrIdentity = errors.New("opened node is not the verified KEYZ keyboard")
	// ErrDisconnected reports that a verified node disappeared.
	ErrDisconnected = errors.New("keyboard node disconnected")
	// ErrInstance reports that a node name now designates another device
	// instance than the verified one.
	ErrInstance = errors.New("keyboard instance changed")
	// ErrClosed reports use of a transport without an active descriptor.
	ErrClosed = errors.New("keyboard transport closed")
	// ErrReadOnly reports an attempted write on a recovery inspection transport.
	ErrReadOnly = errors.New("keyboard transport opened for inspection only")
)

func allowedScan(scan inputplan.ScanCode) bool { return scan == capsScan }

func allowedCode(code inputplan.KeyCode) bool {
	return code == inputplan.KeyCapsLock || code == inputplan.KeyF5
}

// bound applies an upper limit while respecting an earlier caller deadline.
func bound(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, opTimeout)
}
