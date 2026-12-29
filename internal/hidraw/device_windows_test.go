package hidraw

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"keyz-elite-400/internal/keyz"
)

func TestStructuresHaveTheWindowsSize(t *testing.T) {
	if got := unsafe.Sizeof(attributes{}); got != 12 {
		t.Errorf("HIDD_ATTRIBUTES: %d bytes", got)
	}
	if got := unsafe.Sizeof(capabilities{}); got != 64 {
		t.Errorf("HIDP_CAPS: %d bytes", got)
	}
}

func TestMatchPath(t *testing.T) {
	for path, want := range map[string]bool{
		`\\?\HID#VID_258A&PID_019D&MI_01&Col05#8&1&0&0004#{4d1e55b2-f16f-11cf-88cb-001111000030}`: true,
		`\\?\hid#vid_258a&pid_019d&mi_00#8&1&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`:       false,
		`\\?\hid#vid_258a&pid_0150&mi_01&col05#8&1&0&0004#{4d1e55b2-f16f-11cf-88cb-001111000030}`: false,
		`C:\hid#vid_258a&pid_019d&mi_01&col05`:                                                    false,
	} {
		if got := matchPath(path); got != want {
			t.Errorf("matchPath(%q) = %v", path, got)
		}
	}
}

func TestMatchCapabilities(t *testing.T) {
	vendor := capabilities{usagePage: usagePage, usage: usage, featureSize: 520}
	if !vendor.match() {
		t.Error("vendor collection refused")
	}
	for _, other := range []capabilities{
		{usagePage: 1, usage: 6},
		{usagePage: usagePage, usage: usage, featureSize: 64},
		{usagePage: usagePage, usage: 1, featureSize: 520},
	} {
		if other.match() {
			t.Errorf("unexpected collection accepted: %+v", other)
		}
	}
}

func TestSendRefusesUnsupportedReports(t *testing.T) {
	device := &Device{handle: windows.InvalidHandle}
	for name, report := range map[string]keyz.Report{
		"empty":    {},
		"receiver": {0x13},
		"almost":   func() keyz.Report { r := keyz.ProfileQuery().Report(); r[519] ^= 1; return r }(),
	} {
		if err := device.Send(context.Background(), report); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	write, err := keyz.WriteReport(keyz.Profile{10: 1, 0x38: 0xff, 0x39: 0xff, 0x3a: 20, 126: 0x5a, 127: 0xa5})
	if err != nil {
		t.Fatal(err)
	}
	drawing, err := keyz.Drawing{Background: keyz.Color{B: 255}}.Report()
	if err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for name, report := range map[string]keyz.Report{
		"colors": drawing,
		"query":  keyz.ProfileQuery().Report(), "write": write,
		"key query": keyz.KeymapQuery().Report(), "keys": keyz.FactoryKeymap().Report(),
		"macro query": keyz.MacroQuery().Report(), "macros": keyz.MacroBlock{}.Report(),
	} {
		if err := device.Send(context.Background(), report); !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
			t.Errorf("%s stopped before the device: %v", name, err)
		}
		if err := device.Send(stopped, report); !errors.Is(err, context.Canceled) {
			t.Errorf("%s sent after a cancellation: %v", name, err)
		}
	}
}

func TestOnlyTimeoutsCanBeRetried(t *testing.T) {
	if err := timeout(windows.ERROR_SEM_TIMEOUT); !errors.Is(err, syscall.ETIMEDOUT) || !errors.Is(err, windows.ERROR_SEM_TIMEOUT) {
		t.Errorf("timeout not recognized: %v", err)
	}
	if err := timeout(windows.ERROR_GEN_FAILURE); errors.Is(err, syscall.ETIMEDOUT) {
		t.Errorf("failure taken for a timeout: %v", err)
	}
}

// requestOplock is a request which stays pending until someone else opens the
// file (FSCTL_REQUEST_OPLOCK_LEVEL_1). Wine does not support it.
const requestOplock = 0x90000

func newPendingFile(t *testing.T) windows.Handle {
	t.Helper()
	name, err := windows.UTF16PtrFromString(filepath.Join(t.TempDir(), "pending"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.CREATE_NEW, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(file) })
	return file
}

func TestPendingTransferIsCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := transfer(ctx, newPendingFile(t), requestOplock, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, syscall.ETIMEDOUT) {
		t.Errorf("cancelled transfer: %v", err)
	}
	if elapsed := time.Since(start); elapsed > transferTimeout/2 {
		t.Errorf("returned after %v", elapsed)
	}
}

func TestPendingTransferTimesOut(t *testing.T) {
	if _, err := transfer(context.Background(), newPendingFile(t), requestOplock, nil, nil); !errors.Is(err, syscall.ETIMEDOUT) {
		t.Errorf("pending transfer: %v", err)
	}
}

func TestForeignCancellationIsNotATimeout(t *testing.T) {
	file := newPendingFile(t)
	done := make(chan error, 1)
	go func() {
		_, err := transfer(context.Background(), file, requestOplock, nil, nil)
		done <- err
	}()
	for {
		select {
		case err := <-done:
			if !errors.Is(err, windows.ERROR_OPERATION_ABORTED) || errors.Is(err, syscall.ETIMEDOUT) {
				t.Errorf("foreign cancellation: %v", err)
			}
			return
		case <-time.After(10 * time.Millisecond):
			_ = windows.CancelIoEx(file, nil)
		}
	}
}

// Any device proves that the properties are read correctly.
func TestArrivalDate(t *testing.T) {
	disks := windows.GUID{Data1: 0x53f56307, Data2: 0xb6bf, Data3: 0x11d0, Data4: [8]byte{0x94, 0xf2, 0x00, 0xa0, 0xc9, 0x1e, 0xfb, 0x8b}}
	paths, err := windows.CM_Get_Device_Interface_List("", &disks, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		t.Skipf("no disk to read: %v", err)
	}
	date, err := arrivalDate(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	arrival := time.Unix(0, date.Nanoseconds())
	if arrival.Year() < 2015 || arrival.After(time.Now().Add(time.Hour)) {
		t.Errorf("unexpected arrival: %v", arrival)
	}
	if _, err := arrivalDate(`\\?\hid#missing`); err == nil {
		t.Error("missing device accepted")
	}
}

func TestConnectionIsEmptyWithoutArrivalDate(t *testing.T) {
	if got := (&Device{path: `\\?\hid#missing`}).Connection(); got != "" {
		t.Errorf("connection %q", got)
	}
}
