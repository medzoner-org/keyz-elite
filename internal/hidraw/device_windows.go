// Package hidraw implements the Feature-report transport.
//
// On Windows, Send only accepts the reports which this program builds: the queries of
// the wired keyboard, its lighting profile, its colors, its keys and its
// macros.
package hidraw

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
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

	// transferTimeout is the Linux one, which engine.RetryBudget relies on.
	transferTimeout = 5 * time.Second
)

// ErrUnsupported is returned before the report reaches the keyboard.
var ErrUnsupported = errors.New("this operation is not supported on Windows yet")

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
	return windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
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

// queries are the only reports which ask for data.
var queries = []keyz.Report{
	keyz.IdentityQuery().Report(), keyz.ProfileQuery().Report(),
	keyz.KeymapQuery().Report(), keyz.MacroQuery().Report(),
}

type Device struct {
	handle windows.Handle
	path   string
}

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
	return &Device{handle: handle, path: path}, nil
}

func (d *Device) Send(ctx context.Context, report keyz.Report) error {
	write := keyz.IsProfileWrite(report) || keyz.IsKeysWrite(report) || keyz.IsDrawingWrite(report)
	if !write && !slices.Contains(queries, report) {
		return ErrUnsupported
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// A write which has started is not interrupted by the caller, only by the
	// transfer timeout. The engine then reads the result back.
	if write {
		ctx = context.WithoutCancel(ctx)
	}
	if _, err := transfer(ctx, d.handle, ioctlSetFeature, report[:], nil); err != nil {
		return fmt.Errorf("SET_FEATURE: %w", err)
	}
	return nil
}

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	report := keyz.Report{0x09}
	n, err := transfer(ctx, d.handle, ioctlGetFeature, report[:], report[:])
	if err != nil {
		return nil, fmt.Errorf("GET_FEATURE: %w", err)
	}
	if n < 1 || n > size {
		return nil, fmt.Errorf("invalid GET_FEATURE length (%d bytes)", n)
	}
	return report[:n:n], nil
}

func (d *Device) Close() error { return windows.CloseHandle(d.handle) }

// transfer never returns while Windows can still use the buffers. A transfer
// which is cancelled may already have reached the keyboard.
// The timeout asks for the cancellation: a driver slow to honor it delays the
// return, since the buffers cannot be released before.
func transfer(ctx context.Context, handle windows.Handle, code uint32, in, out []byte) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(event)
	pending := &windows.Overlapped{HEvent: event}
	inData, outData := unsafe.SliceData(in), unsafe.SliceData(out)
	var pinner runtime.Pinner
	defer pinner.Unpin()
	pinner.Pin(pending)
	if inData != nil {
		pinner.Pin(inData)
	}
	if outData != nil {
		pinner.Pin(outData)
	}
	err = windows.DeviceIoControl(handle, code, inData, uint32(len(in)), outData, uint32(len(out)), nil, pending)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, timeout(err)
	}
	limited, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	cancelled := make(chan error, 1)
	stop := context.AfterFunc(limited, func() {
		cancelled <- windows.CancelIoEx(handle, pending)
	})
	var n uint32
	err = windows.GetOverlappedResult(handle, pending, &n, true)
	// Someone else may have cancelled first: only our own success is a timeout.
	expired := !stop() && <-cancelled == nil
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if expired && errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
		return 0, syscall.ETIMEDOUT
	}
	if err != nil {
		return 0, timeout(err)
	}
	return int(n), nil
}

// timeout lets the engine recognize a transfer which timed out, and only that.
func timeout(err error) error {
	if errors.Is(err, windows.ERROR_SEM_TIMEOUT) || errors.Is(err, windows.ERROR_TIMEOUT) {
		return fmt.Errorf("%w: %w", syscall.ETIMEDOUT, err)
	}
	return err
}
