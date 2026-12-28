// Package hidraw implements the Feature-report transport.
//
// On Windows it can only read: Send refuses every report which is not a known
// query, until writes have been tried on that system.
package hidraw

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"keyz-elite-400/internal/keyz"
)

const (
	vendorID  = 0x258a
	productID = 0x019d
	usagePage = 0xff02
	usage     = 0x02
	size      = len(keyz.Report{})

	// Wired keyboard, USB interface 01. Windows gives each top-level
	// collection its own path, so the vendor one is not held by the system.
	pathPrefix = `\\?\hid#vid_258a&pid_019d&mi_01&`

	ioctlSetFeature = 0xb0191
	ioctlGetFeature = 0xb0192
	hidpSuccess     = 0x110000
)

// ErrReadOnly is returned before a report which could change the keyboard.
var ErrReadOnly = errors.New("only reads are supported on Windows")

var (
	hidInterface = windows.GUID{
		Data1: 0x4d1e55b2, Data2: 0xf16f, Data3: 0x11cf,
		Data4: [8]byte{0x88, 0xcb, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30},
	}

	hid               = windows.NewLazySystemDLL("hid.dll")
	getAttributes     = hid.NewProc("HidD_GetAttributes")
	getPreparsedData  = hid.NewProc("HidD_GetPreparsedData")
	freePreparsedData = hid.NewProc("HidD_FreePreparsedData")
	getCaps           = hid.NewProc("HidP_GetCaps")
)

// attributes is HIDD_ATTRIBUTES.
type attributes struct {
	size                     uint32
	vendor, product, version uint16
}

// capabilities is HIDP_CAPS.
type capabilities struct {
	usage, usagePage                   uint16
	inputSize, outputSize, featureSize uint16
	_                                  [27]uint16
}

func (c capabilities) match() bool {
	return c.usagePage == usagePage && c.usage == usage && int(c.featureSize) == size
}

func matchPath(path string) bool {
	return strings.HasPrefix(strings.ToLower(path), pathPrefix)
}

func Discover() ([]string, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &hidInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if errors.Is(err, windows.ERROR_NO_SUCH_DEVICE_INTERFACE) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("HID discovery: %w", err)
	}
	var found []string
	for _, path := range paths {
		if !matchPath(path) {
			continue
		}
		ok, err := inspect(path)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			continue // Unplugged during the enumeration.
		}
		if err != nil {
			return nil, fmt.Errorf("HID discovery: %w", err)
		}
		if ok {
			found = append(found, path)
		}
	}
	return found, nil
}

// inspect asks for no access right: it works on collections held by Windows.
func inspect(path string) (ok bool, err error) {
	handle, err := open(path, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(handle)) }()
	return match(handle)
}

func open(path string, access, share uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, 0, 0)
}

func match(handle windows.Handle) (bool, error) {
	id := attributes{size: uint32(unsafe.Sizeof(attributes{}))}
	if ok, _, err := getAttributes.Call(uintptr(handle), uintptr(unsafe.Pointer(&id))); byte(ok) == 0 {
		return false, fmt.Errorf("HID identity: %w", err)
	}
	if id.vendor != vendorID || id.product != productID {
		return false, nil
	}
	var data uintptr
	if ok, _, err := getPreparsedData.Call(uintptr(handle), uintptr(unsafe.Pointer(&data))); byte(ok) == 0 {
		return false, fmt.Errorf("HID collection: %w", err)
	}
	defer freePreparsedData.Call(data)
	var caps capabilities
	if status, _, _ := getCaps.Call(data, uintptr(unsafe.Pointer(&caps))); uint32(status) != hidpSuccess {
		return false, fmt.Errorf("HID capabilities: status %#x", uint32(status))
	}
	return caps.match(), nil
}

type Device struct{ handle windows.Handle }

// Open refuses to share the collection: no other program can use it meanwhile.
func Open(ctx context.Context, path string) (*Device, error) {
	if !matchPath(path) {
		return nil, errors.New("unexpected HID path")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	handle, err := open(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
	if err != nil {
		return nil, fmt.Errorf("exclusive HID open (close other clients): %w", err)
	}
	ok, err := match(handle)
	if err == nil && !ok {
		err = errors.New("unexpected USB identity or HID collection")
	}
	if err := errors.Join(err, ctx.Err()); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(handle))
	}
	return &Device{handle: handle}, nil
}

func (d *Device) Send(ctx context.Context, report keyz.Report) error {
	if report != keyz.IdentityQuery().Report() && report != keyz.ProfileQuery().Report() {
		return ErrReadOnly
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var n uint32
	if err := windows.DeviceIoControl(d.handle, ioctlSetFeature, &report[0], uint32(size), nil, 0, &n, nil); err != nil {
		return fmt.Errorf("SET_FEATURE: %w", timeout(err))
	}
	return ctx.Err()
}

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report := keyz.Report{0x09}
	var n uint32
	if err := windows.DeviceIoControl(d.handle, ioctlGetFeature, &report[0], uint32(size), &report[0], uint32(size), &n, nil); err != nil {
		return nil, fmt.Errorf("GET_FEATURE: %w", timeout(err))
	}
	if n < 1 || int(n) > size {
		return nil, fmt.Errorf("invalid GET_FEATURE length (%d bytes)", n)
	}
	return report[:n:n], ctx.Err()
}

func (d *Device) Close() error { return windows.CloseHandle(d.handle) }

// timeout lets the engine recognize a transfer which timed out, and only that.
func timeout(err error) error {
	if errors.Is(err, windows.ERROR_SEM_TIMEOUT) || errors.Is(err, windows.ERROR_TIMEOUT) {
		return fmt.Errorf("%w: %w", syscall.ETIMEDOUT, err)
	}
	return err
}
