// Package hidraw implements the Feature-report transport.
//
// On macOS, Send only accepts the known queries and changes.
package hidraw

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/IOKitLib.h>
#include <IOKit/hid/IOHIDDevice.h>
#include <IOKit/hid/IOHIDKeys.h>

static int numberProperty(io_service_t service, CFStringRef key) {
	CFTypeRef value = IORegistryEntryCreateCFProperty(service, key, kCFAllocatorDefault, 0);
	int number = -1;
	if (value && CFGetTypeID(value) == CFNumberGetTypeID()) CFNumberGetValue(value, kCFNumberIntType, &number);
	if (value) CFRelease(value);
	return number;
}

static bool isUSB(io_service_t service) {
	CFTypeRef value = IORegistryEntryCreateCFProperty(service, CFSTR(kIOHIDTransportKey), kCFAllocatorDefault, 0);
	bool usb = value && CFEqual(value, CFSTR("USB"));
	if (value) CFRelease(value);
	return usb;
}

// copyDescriptor returns NULL when there is none.
static CFDataRef copyDescriptor(io_service_t service) {
	CFTypeRef value = IORegistryEntryCreateCFProperty(service, CFSTR(kIOHIDReportDescriptorKey), kCFAllocatorDefault, 0);
	if (value && CFGetTypeID(value) != CFDataGetTypeID()) {
		CFRelease(value);
		return NULL;
	}
	return value;
}

static int vendorOf(io_service_t service) { return numberProperty(service, CFSTR(kIOHIDVendorIDKey)); }
static int productOf(io_service_t service) { return numberProperty(service, CFSTR(kIOHIDProductIDKey)); }

static kern_return_t listDevices(io_iterator_t *devices) {
	return IOServiceGetMatchingServices(MACH_PORT_NULL, IOServiceMatching(kIOHIDDeviceKey), devices);
}

static io_service_t findDevice(uint64_t id) {
	return IOServiceGetMatchingService(MACH_PORT_NULL, IORegistryEntryIDMatching(id));
}
*/
import "C"

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"unsafe"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/privatefile"
	"keyz-elite-400/internal/statedir"
)

const (
	vendorID  = 0x258a
	productID = 0x019d
	size      = len(keyz.Report{})
)

// ErrUnsupported is returned before the report reaches the keyboard.
var ErrUnsupported = errors.New("this operation is not supported on macOS")

// ioError is an IOReturn.
type ioError uint32

const (
	notPermitted   ioError = 0xe00002e2 // kIOReturnNotPermitted
	notPrivileged  ioError = 0xe00002c1 // kIOReturnNotPrivileged
	timedOut       ioError = 0xe00002d6 // kIOReturnTimeout
	usbTimedOut    ioError = 0xe0004051 // kIOUSBTransactionTimeout
	permissionHelp         = "allow this program, or the terminal which runs it, in System Settings > Privacy & Security > Input Monitoring, then open it again"
)

func (e ioError) Error() string {
	if e.Is(os.ErrPermission) {
		return fmt.Sprintf("macOS refused the access (%#x): %s", uint32(e), permissionHelp)
	}
	return fmt.Sprintf("macOS error %#x", uint32(e))
}

// Is lets the engine send again a query which timed out, and only that.
func (e ioError) Is(target error) bool {
	switch target {
	case os.ErrPermission:
		return e == notPermitted || e == notPrivileged
	case syscall.ETIMEDOUT:
		return e == timedOut || e == usbTimedOut
	}
	return false
}

func check(result C.IOReturn) error {
	if result == C.kIOReturnSuccess {
		return nil
	}
	return ioError(uint32(result))
}

// Discover returns registry identifiers. It opens nothing, so it needs no permission.
func Discover() ([]string, error) {
	var devices C.io_iterator_t
	if err := check(C.listDevices(&devices)); err != nil {
		return nil, fmt.Errorf("HID discovery: %w", err)
	}
	defer C.IOObjectRelease(devices)
	var found []string
	for service := C.IOIteratorNext(devices); service != 0; service = C.IOIteratorNext(devices) {
		id, ok := identify(service)
		C.IOObjectRelease(service)
		if ok {
			found = append(found, id)
		}
	}
	return found, nil
}

func descriptor(service C.io_service_t) []byte {
	data := C.copyDescriptor(service)
	if data == 0 {
		return nil
	}
	defer C.CFRelease(C.CFTypeRef(data))
	return C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(data)), C.int(C.CFDataGetLength(data)))
}

func identify(service C.io_service_t) (string, bool) {
	if C.vendorOf(service) != vendorID || C.productOf(service) != productID ||
		!bool(C.isUSB(service)) || !bytes.Contains(descriptor(service), []byte(vendorCollection)) {
		return "", false
	}
	var id C.uint64_t
	if C.IORegistryEntryGetRegistryEntryID(service, &id) != C.KERN_SUCCESS {
		return "", false // Unplugged meanwhile.
	}
	return strconv.FormatUint(uint64(id), 10), true
}

// Connection is the registry identifier, which macOS never reuses before a restart.
type Connection string

type Device struct {
	lock       *os.File
	ref        C.IOHIDDeviceRef
	connection Connection
}

func (d *Device) Connection() Connection { return d.connection }

// Open shares the interface: seizing it would also take its other collections, such as
// the media keys, away from macOS. A lock keeps the other KEYZ programs of the user away.
// Any other program can still answer between two reports, which the headers and the
// repeated reads of the engine only make unlikely to pass.
func Open(ctx context.Context, path string) (*Device, error) {
	id, err := strconv.ParseUint(path, 10, 64)
	if err != nil {
		return nil, errors.New("unexpected HID identifier")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	service := C.findDevice(C.uint64_t(id))
	if service == 0 {
		return nil, errors.New("the keyboard was unplugged")
	}
	defer C.IOObjectRelease(service)
	if actual, ok := identify(service); !ok || actual != path {
		return nil, errors.New("unexpected USB identity or HID collection")
	}
	lock, err := acquire()
	if err != nil {
		return nil, fmt.Errorf("exclusive keyboard lock (close other clients): %w", err)
	}
	ref, err := openService(service)
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return &Device{lock: lock, ref: ref, connection: Connection(path)}, nil
}

// acquire never waits.
func acquire() (*os.File, error) {
	dir, _, err := statedir.Open()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return privatefile.Lock(root, "keyboard.lock", privatefile.Exclusive)
}

func openService(service C.io_service_t) (C.IOHIDDeviceRef, error) {
	ref := C.IOHIDDeviceCreate(C.kCFAllocatorDefault, service)
	if ref == 0 {
		return 0, errors.New("HID device unavailable")
	}
	if err := check(C.IOHIDDeviceOpen(ref, C.kIOHIDOptionsTypeNone)); err != nil {
		C.CFRelease(C.CFTypeRef(ref))
		return 0, fmt.Errorf("HID open: %w", err)
	}
	return ref, nil
}

// Send cannot be interrupted once macOS has started the request, nor can Receive.
// A late success stays a success: the engine reads the result back.
func (d *Device) Send(ctx context.Context, report keyz.Report) error {
	if !keyz.IsQuery(report) && !keyz.IsWrite(report) {
		return ErrUnsupported
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(C.IOHIDDeviceSetReport(d.ref, C.kIOHIDReportTypeFeature, C.CFIndex(report[0]),
		(*C.uint8_t)(unsafe.Pointer(&report[0])), C.CFIndex(size))); err != nil {
		return fmt.Errorf("SET_FEATURE: %w", err)
	}
	return nil
}

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	report := keyz.Report{0x09}
	n := C.CFIndex(size)
	if err := check(C.IOHIDDeviceGetReport(d.ref, C.kIOHIDReportTypeFeature, C.CFIndex(report[0]),
		(*C.uint8_t)(unsafe.Pointer(&report[0])), &n)); err != nil {
		return nil, fmt.Errorf("GET_FEATURE: %w", err)
	}
	if n < 1 || int(n) > size {
		return nil, fmt.Errorf("invalid GET_FEATURE length (%d bytes)", int(n))
	}
	return report[:n:n], ctx.Err()
}

func (d *Device) Close() error {
	err := check(C.IOHIDDeviceClose(d.ref, C.kIOHIDOptionsTypeNone))
	C.CFRelease(C.CFTypeRef(d.ref))
	return errors.Join(err, d.lock.Close())
}
