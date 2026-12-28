// Package hidraw implements the Linux Feature-report transport.
package hidraw

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	vendorID   = 0x258a
	productID  = 0x019d
	busUSB     = 3
	size       = 520
	getRawInfo = 0x80084803
	feature    = (3 << 30) | (size << 16) | ('H' << 8)
)

const vendorCollection = "\x06\x02\xff\x09\x02\xa1\x01\x85\x09\x15\x00\x26\xff\x00\x75\x08" +
	"\x95\x07\x09\x02\x81\x00\x15\x00\x26\xff\x00\x19\x01\x29\x02" +
	"\x75\x08\x96\x07\x02\xb1\x02\xc0"

var nodeName = regexp.MustCompile(`^hidraw[0-9]+$`)

func Discover() ([]string, error) { return discover("/sys/class/hidraw") }

func discover(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hidraw discovery: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if !nodeName.MatchString(entry.Name()) {
			continue
		}
		sysDevice := filepath.Join(root, entry.Name(), "device")
		ok, err := match(sysDevice)
		if errors.Is(err, os.ErrNotExist) {
			continue // Débranchement pendant l’énumération.
		}
		if err != nil {
			return nil, fmt.Errorf("sysfs read: %w", err)
		}
		if ok {
			paths = append(paths, filepath.Join("/dev", entry.Name()))
		}
	}
	return paths, nil
}

func match(sysDevice string) (bool, error) {
	uevent, err := os.ReadFile(filepath.Join(sysDevice, "uevent"))
	if err != nil {
		return false, err
	}
	id := fmt.Sprintf("HID_ID=%04X:%08X:%08X", busUSB, vendorID, productID)
	if !slices.Contains(strings.Split(string(uevent), "\n"), id) {
		return false, nil
	}
	realDevice, err := filepath.EvalSymlinks(sysDevice)
	if err != nil {
		return false, err
	}
	number, err := os.ReadFile(filepath.Join(filepath.Dir(realDevice), "bInterfaceNumber"))
	if err != nil || strings.TrimSpace(string(number)) != "01" {
		return false, err
	}
	descriptor, err := os.ReadFile(filepath.Join(realDevice, "report_descriptor"))
	if err != nil {
		return false, err
	}
	return bytes.Contains(descriptor, []byte(vendorCollection)), nil
}

// Connection identifies a Linux HID instance, not a physical serial number.
// It changes on unplug/replug even if the kernel reuses the hidraw node.
type Connection string

type Device struct {
	file       *os.File
	connection Connection
}

func (d *Device) Connection() Connection { return d.connection }

func Open(ctx context.Context, path string) (*Device, error) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return nil, errors.New("hidraw ioctls are only supported on amd64 and arm64")
	}
	if filepath.Dir(path) != "/dev" || !nodeName.MatchString(filepath.Base(path)) {
		return nil, errors.New("unexpected hidraw path")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("hidraw open: %w", err)
	}
	device := &Device{file: f}
	if err := device.lockAndValidate(ctx); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return device, nil
}

func (d *Device) lockAndValidate(ctx context.Context) error {
	info, err := d.file.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return errors.New("the opened node is not a character device")
	}
	if err := lock(d.file); err != nil {
		return fmt.Errorf("exclusive hidraw lock (close other clients): %w", err)
	}
	var id struct {
		bus             uint32
		vendor, product uint16
	}
	if _, err := d.ioctl(ctx, getRawInfo, unsafe.Pointer(&id)); err != nil {
		return fmt.Errorf("kernel hidraw identity: %w", err)
	}
	if id.bus != busUSB || id.vendor != vendorID || id.product != productID {
		return errors.New("kernel identity differs from the wired KEYZ")
	}
	dev := info.Sys().(*syscall.Stat_t).Rdev
	path := fmt.Sprintf("/sys/dev/char/%d:%d/device", unix.Major(dev), unix.Minor(dev))
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("HID instance: %w", err)
	}
	ok, err := match(realPath)
	if err != nil {
		return fmt.Errorf("sysfs validation: %w", err)
	}
	if !ok {
		return errors.New("unexpected USB interface or HID collection")
	}
	d.connection = Connection(realPath)
	return ctx.Err()
}

func (d *Device) Send(ctx context.Context, report [size]byte) error {
	n, err := d.ioctl(ctx, feature|6, unsafe.Pointer(&report[0]))
	if err != nil {
		return fmt.Errorf("SET_FEATURE: %w", err)
	}
	if n != len(report) {
		return fmt.Errorf("incomplete SET_FEATURE (%d bytes)", n)
	}
	return nil
}

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	report := [size]byte{0x09}
	n, err := d.ioctl(ctx, feature|7, unsafe.Pointer(&report[0]))
	if err != nil {
		return nil, fmt.Errorf("GET_FEATURE: %w", err)
	}
	if n < 1 || n > len(report) {
		return nil, fmt.Errorf("invalid GET_FEATURE length (%d bytes)", n)
	}
	return report[:n:n], nil
}

func (d *Device) Close() error { return d.file.Close() }

func lock(f *os.File) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var lockErr error
	if err := raw.Control(func(fd uintptr) { lockErr = unix.Flock(int(fd), unix.LOCK_EX|unix.LOCK_NB) }); err != nil {
		return err
	}
	return lockErr
}

// Linux owns the timeout once a synchronous USB ioctl has started. Cancel
// before/after it rather than leaking a goroutine or unlocking a live fd.
func (d *Device) ioctl(ctx context.Context, req uintptr, data unsafe.Pointer) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	raw, err := d.file.SyscallConn()
	if err != nil {
		return 0, err
	}
	var n uintptr
	var errno unix.Errno
	if err := raw.Control(func(fd uintptr) {
		n, _, errno = unix.Syscall(unix.SYS_IOCTL, fd, req, uintptr(data))
	}); err != nil {
		return 0, err
	}
	if errno != 0 {
		return 0, errno
	}
	return int(n), ctx.Err()
}
