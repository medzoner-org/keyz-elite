package evdevremap

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

// fakeKernel fakes sysfs-adjacent kernel operations: open returns a real
// descriptor to a scratch file, and ioctls answer from an in-memory table.
// It offers no event read and no node write, mirroring the production
// seam.
type fakeKernel struct {
	t          *testing.T
	dir        string
	mu         sync.Mutex
	files      map[int]*os.File
	names      map[int]string
	table      map[string]inputplan.KeyCode
	heldCaps   map[string]inputplan.KeyCode // optional device-side latch, one Caps scancode per node
	id         inputID
	ioctls     []uintptr
	access     []nodeAccess
	dead       bool
	onOpen     func(path string)
	onGet      func()
	onSet      func(name string, code inputplan.KeyCode)
	rawKeycode func(name string, code uint32) uint32
}

// These transitions run synchronously between fake ioctls or inside onSet.
// A nil latch models translation through the current table on every edge.
func (k *fakeKernel) pressCaps(node string) inputplan.KeyCode {
	if code, held := k.heldCaps[node]; held {
		return code // repeat
	}
	code := k.table[node]
	if k.heldCaps != nil {
		k.heldCaps[node] = code
	}
	return code
}

func (k *fakeKernel) releaseCaps(node string) inputplan.KeyCode {
	if k.heldCaps == nil {
		return k.table[node]
	}
	code := k.heldCaps[node]
	delete(k.heldCaps, node)
	return code
}

func newFakeKernel(t *testing.T, dir string) *fakeKernel {
	return &fakeKernel{
		t:     t,
		dir:   dir,
		files: map[int]*os.File{},
		names: map[int]string{},
		table: map[string]inputplan.KeyCode{},
		id:    inputID{bustype: busUSB, vendor: vendorID, product: productID},
	}
}

func (k *fakeKernel) open(path string, expected deviceNumber, access nodeAccess) (int, error) {
	if expected != deviceNumber(fmt.Sprintf("13:%s", filepath.Base(path)[len("event"):])) {
		return -1, ErrIdentity
	}
	if k.onOpen != nil {
		k.onOpen(path)
	}
	file, err := os.CreateTemp(k.dir, "event")
	if err != nil {
		return -1, err
	}
	fd := int(file.Fd())
	k.mu.Lock()
	defer k.mu.Unlock()
	k.files[fd] = file
	k.names[fd] = filepath.Base(path)
	k.access = append(k.access, access)
	return fd, nil
}

func (k *fakeKernel) close(fd int) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	file := k.files[fd]
	if file == nil {
		return errors.New("unknown descriptor")
	}
	delete(k.files, fd)
	delete(k.names, fd)
	return file.Close()
}

func (k *fakeKernel) ioctl(fd int, req uintptr, data unsafe.Pointer) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.ioctls = append(k.ioctls, req)
	if k.dead {
		return 0, unix.ENODEV
	}
	switch req {
	case evioCGID:
		*(*inputID)(data) = k.id
		return int(inputIDSize), nil
	case evioCGKeyCodeV2:
		entry := (*inputKeymapEntry)(data)
		code, ok := k.table[k.names[fd]]
		if !ok {
			return 0, unix.ENODEV
		}
		entry.keycode = uint32(code)
		if k.rawKeycode != nil {
			entry.keycode = k.rawKeycode(k.names[fd], entry.keycode)
		}
		entry.len = 4
		binary.LittleEndian.PutUint32(entry.scancode[:4], uint32(capsScan))
		if k.onGet != nil {
			k.onGet()
		}
		return int(keymapSize), nil
	case evioCSKeyCodeV2:
		entry := (*inputKeymapEntry)(data)
		if entry.flags != 0 || entry.len != 4 || entry.index != 0 {
			k.t.Errorf("SET entry flags=%d len=%d index=%d; want 0, 4, 0", entry.flags, entry.len, entry.index)
		}
		if binary.LittleEndian.Uint32(entry.scancode[:4]) != uint32(capsScan) {
			k.t.Errorf("SET entry scancode = %x; want the Caps Lock scancode", entry.scancode)
		}
		if entry.scancode[4] != 0 {
			k.t.Errorf("SET entry carries bytes beyond the Caps Lock scancode")
		}
		name, code := k.names[fd], inputplan.KeyCode(entry.keycode)
		if k.onSet != nil {
			k.onSet(name, code)
		}
		k.table[name] = code
		return int(keymapSize), nil
	default:
		k.t.Errorf("unexpected ioctl request %#x", req)
		return 0, unix.EINVAL
	}
}

func (k *fakeKernel) requests() []uintptr {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.ioctls)
}

func (k *fakeKernel) clearRequests() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.ioctls = nil
}

func (k *fakeKernel) openFiles() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.files)
}

type fixture struct {
	sysRoot string
	devRoot string
	k       *fakeKernel
	tr      *Transport
}

func TestWriteDoesNotSetKeycodeWhenReadCancels(t *testing.T) {
	f := openFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.k.onGet = cancel
	f.k.clearRequests()
	err := f.tr.Write(ctx, f.ids()[0], capsScan, inputplan.KeyF5)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("write error = %v; want cancellation", err)
	}
	if got := f.k.requests(); !slices.Equal(got, []uintptr{evioCGKeyCodeV2}) {
		t.Fatalf("ioctls = %x; want only the final read", got)
	}
}

func (f *fixture) ids() [2]inputplan.InterfaceID {
	return [2]inputplan.InterfaceID{
		inputplan.InterfaceID(f.tr.nodes[0].name),
		inputplan.InterfaceID(f.tr.nodes[1].name),
	}
}

// openFixture builds a fake sysfs with the verified pair and opens a
// transport on it. Hooks run before the transport opens the nodes.
func openFixture(t *testing.T, hooks ...func(*fakeKernel)) *fixture {
	t.Helper()
	base := t.TempDir()
	sysRoot := filepath.Join(base, "class", "input")
	devRoot := filepath.Join(base, "dev")
	for _, dir := range []string{sysRoot, devRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	usb := filepath.Join(base, "usb1-13")
	usbHost(t, usb, "258a", "019d")
	for i, name := range []string{"event1", "event2"} {
		input := filepath.Join(usb, fmt.Sprintf("1-13:1.%d", i), "hid", fmt.Sprintf("input%d", i+1))
		inputDevice(t, input, keyBitmap)
		evNode(t, sysRoot, name, input)
	}
	k := newFakeKernel(t, devRoot)
	k.table["event1"] = inputplan.KeyCapsLock
	k.table["event2"] = inputplan.KeyCapsLock
	for _, hook := range hooks {
		hook(k)
	}
	tr, err := openTransport(t.Context(), k, sysRoot, devRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tr.Close(); err != nil {
			t.Error(err)
		}
	})
	return &fixture{sysRoot: sysRoot, devRoot: devRoot, k: k, tr: tr}
}

func TestClosedTransportRefusesWithoutIoctl(t *testing.T) {
	f := openFixture(t)
	if err := f.tr.Close(); err != nil {
		t.Fatal(err)
	}
	f.k.clearRequests()
	if err := f.tr.Write(t.Context(), f.ids()[0], capsScan, inputplan.KeyF5); !errors.Is(err, ErrClosed) {
		t.Fatalf("write = %v; want closed transport refusal", err)
	}
	if len(f.k.requests()) != 0 || f.k.openFiles() != 0 {
		t.Fatal("closed transport issued ioctl or leaked descriptors")
	}
}

func TestTableOperationsIssueOnlyKeymapIoctls(t *testing.T) {
	f := openFixture(t)
	ctx := t.Context()
	ids := f.ids()

	for _, id := range ids {
		code, err := f.tr.Read(ctx, id, capsScan)
		if err != nil || code != inputplan.KeyCapsLock {
			t.Fatalf("Read(%s) = %d, %v; want Caps Lock", id, code, err)
		}
	}
	if err := f.tr.Check(ctx, ids[0], capsScan, inputplan.KeyF5); err != nil {
		t.Fatal(err)
	}
	if err := f.tr.Write(ctx, ids[0], capsScan, inputplan.KeyF5); err != nil {
		t.Fatal(err)
	}
	if code, err := f.tr.Read(ctx, ids[0], capsScan); err != nil || code != inputplan.KeyF5 {
		t.Fatalf("Read after Write = %d, %v; want F5", code, err)
	}
	if code, err := f.tr.Read(ctx, ids[1], capsScan); err != nil || code != inputplan.KeyCapsLock {
		t.Fatalf("second node = %d, %v; want untouched Caps Lock", code, err)
	}
	if err := f.tr.Write(ctx, ids[0], capsScan, inputplan.KeyCapsLock); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.tr.Read(ctx, ids[0], capsScan); code != inputplan.KeyCapsLock {
		t.Fatalf("restored code = %d; want Caps Lock", code)
	}

	for _, req := range f.k.requests() {
		if req != evioCGID && req != evioCGKeyCodeV2 && req != evioCSKeyCodeV2 {
			t.Fatalf("ioctl %#x is not a keymap-table control", req)
		}
	}
	if f.k.table["event1"] != inputplan.KeyCapsLock || f.k.table["event2"] != inputplan.KeyCapsLock {
		t.Fatalf("table = %v; want both nodes back on Caps Lock", f.k.table)
	}
}

func TestCheckIssuesNoWrite(t *testing.T) {
	f := openFixture(t)
	f.k.clearRequests()
	if err := f.tr.Check(t.Context(), f.ids()[0], capsScan, inputplan.KeyF5); err != nil {
		t.Fatal(err)
	}
	if got := f.k.requests(); !slices.Equal(got, []uintptr{evioCGKeyCodeV2}) {
		t.Fatalf("Check ioctls = %#x; want a single EVIOCGKEYCODE_V2", got)
	}
	if f.k.table["event1"] != inputplan.KeyCapsLock {
		t.Fatalf("Check changed the table to %d", f.k.table["event1"])
	}
}

func TestRefusesOutOfScopeBeforeAnyIoctl(t *testing.T) {
	f := openFixture(t)
	f.k.clearRequests()
	ctx := t.Context()
	ids := f.ids()
	cases := []struct {
		name string
		call func() error
	}{
		{"foreign scancode read", func() error { _, err := f.tr.Read(ctx, ids[0], 0x7003e); return err }},
		{"foreign scancode check", func() error { return f.tr.Check(ctx, ids[0], 0x7003e, inputplan.KeyF5) }},
		{"foreign scancode write", func() error { return f.tr.Write(ctx, ids[0], 0x7003e, inputplan.KeyF5) }},
		{"foreign destination check", func() error { return f.tr.Check(ctx, ids[0], capsScan, 64) }},
		{"foreign destination write", func() error { return f.tr.Write(ctx, ids[0], capsScan, 64) }},
		{"unknown identity read", func() error { _, err := f.tr.Read(ctx, "event9", capsScan); return err }},
		{"path identity write", func() error { return f.tr.Write(ctx, "/dev/event1", capsScan, inputplan.KeyF5) }},
		{"empty identity check", func() error { return f.tr.Check(ctx, "", capsScan, inputplan.KeyF5) }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); !errors.Is(err, ErrScope) {
				t.Fatalf("error = %v; want ErrScope", err)
			}
		})
	}
	if got := f.k.requests(); len(got) != 0 {
		t.Fatalf("refused calls issued ioctls: %#x", got)
	}
}

func TestRefusesDivergedCurrentMapping(t *testing.T) {
	f := openFixture(t)
	f.k.table["event1"] = 64 // F6 set by another actor.
	ids := f.ids()

	if code, err := f.tr.Read(t.Context(), ids[0], capsScan); err != nil || code != 64 {
		t.Fatalf("Read = %d, %v; want the observed value 64", code, err)
	}
	if err := f.tr.Check(t.Context(), ids[0], capsScan, inputplan.KeyF5); !errors.Is(err, remap.ErrConflict) {
		t.Fatalf("Check error = %v; want remap.ErrConflict", err)
	}
	f.k.clearRequests()
	if err := f.tr.Write(t.Context(), ids[0], capsScan, inputplan.KeyF5); !errors.Is(err, remap.ErrConflict) {
		t.Fatalf("Write error = %v; want remap.ErrConflict", err)
	}
	if f.k.table["event1"] != 64 {
		t.Fatalf("Write changed the diverged mapping to %d", f.k.table["event1"])
	}
	if got := f.k.requests(); slices.Contains(got, evioCSKeyCodeV2) {
		t.Fatalf("diverged mapping was written: %#x", got)
	}
}

func TestRefusesDisconnectedNode(t *testing.T) {
	f := openFixture(t)
	ids := f.ids()
	if err := os.Remove(filepath.Join(f.sysRoot, string(ids[0]), "device")); err != nil {
		t.Fatal(err)
	}

	if _, err := f.tr.Read(t.Context(), ids[0], capsScan); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Read error = %v; want ErrDisconnected", err)
	}
	if err := f.tr.Check(t.Context(), ids[0], capsScan, inputplan.KeyF5); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Check error = %v; want ErrDisconnected", err)
	}
	if err := f.tr.Write(t.Context(), ids[0], capsScan, inputplan.KeyF5); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Write error = %v; want ErrDisconnected", err)
	}
	// The surviving node keeps working.
	if code, err := f.tr.Read(t.Context(), ids[1], capsScan); err != nil || code != inputplan.KeyCapsLock {
		t.Fatalf("surviving node = %d, %v; want Caps Lock", code, err)
	}
	if got := f.k.requests(); slices.Contains(got, evioCSKeyCodeV2) {
		t.Fatalf("disconnected node was written: %#x", got)
	}
}

func TestRefusesDeviceLostAfterVerification(t *testing.T) {
	f := openFixture(t)
	f.k.dead = true // Unplug between the sysfs check and the ioctl.
	if _, err := f.tr.Read(t.Context(), f.ids()[0], capsScan); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("Read error = %v; want ErrDisconnected", err)
	}
}

func TestRefusesInstanceChange(t *testing.T) {
	f := openFixture(t)
	f.k.clearRequests()
	id := f.ids()[0]
	replacement := filepath.Join(filepath.Dir(f.sysRoot), "replugged", "input9")
	if err := os.MkdirAll(replacement, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(f.sysRoot, string(id), "device")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(replacement, link); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tr.Read(t.Context(), id, capsScan); !errors.Is(err, ErrInstance) {
		t.Fatalf("Read error = %v; want ErrInstance", err)
	}
	if err := f.tr.Write(t.Context(), id, capsScan, inputplan.KeyF5); !errors.Is(err, ErrInstance) {
		t.Fatalf("Write error = %v; want ErrInstance", err)
	}
	if got := f.k.requests(); len(got) != 0 {
		t.Fatalf("instance change issued ioctls: %#x", got)
	}
}

func TestOpenRefusesForeignKernelIdentity(t *testing.T) {
	base := t.TempDir()
	sysRoot := filepath.Join(base, "class", "input")
	devRoot := filepath.Join(base, "dev")
	for _, dir := range []string{sysRoot, devRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	usb := filepath.Join(base, "usb1-13")
	usbHost(t, usb, "258a", "019d")
	for i, name := range []string{"event1", "event2"} {
		input := filepath.Join(usb, fmt.Sprintf("input%d", i))
		inputDevice(t, input, keyBitmap)
		evNode(t, sysRoot, name, input)
	}
	k := newFakeKernel(t, devRoot)
	k.id = inputID{bustype: busUSB, vendor: 0x1234, product: productID}

	_, err := openTransport(t.Context(), k, sysRoot, devRoot)
	if !errors.Is(err, ErrIdentity) {
		t.Fatalf("openTransport error = %v; want ErrIdentity", err)
	}
	if files := k.openFiles(); files != 0 {
		t.Fatalf("%d descriptors left open after refusal", files)
	}
}

func TestOpenRefusesInstanceChangeDuringOpen(t *testing.T) {
	base := t.TempDir()
	sysRoot := filepath.Join(base, "class", "input")
	devRoot := filepath.Join(base, "dev")
	for _, dir := range []string{sysRoot, devRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	usb := filepath.Join(base, "usb1-13")
	usbHost(t, usb, "258a", "019d")
	for i, name := range []string{"event1", "event2"} {
		input := filepath.Join(usb, fmt.Sprintf("input%d", i))
		inputDevice(t, input, keyBitmap)
		evNode(t, sysRoot, name, input)
	}
	replacement := filepath.Join(base, "replugged", "input9")
	if err := os.MkdirAll(replacement, 0o700); err != nil {
		t.Fatal(err)
	}
	k := newFakeKernel(t, devRoot)
	k.onOpen = func(path string) {
		if filepath.Base(path) != "event1" {
			return
		}
		link := filepath.Join(sysRoot, "event1", "device")
		if err := os.Remove(link); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(replacement, link); err != nil {
			t.Error(err)
		}
	}

	_, err := openTransport(t.Context(), k, sysRoot, devRoot)
	if !errors.Is(err, ErrInstance) {
		t.Fatalf("openTransport error = %v; want ErrInstance", err)
	}
	if files := k.openFiles(); files != 0 {
		t.Fatalf("%d descriptors left open after refusal", files)
	}
}

func TestEngineApplyAndUndoOnVerifiedPair(t *testing.T) {
	f := openFixture(t)
	ids := f.ids()
	engine := remap.New(f.tr)

	plan, err := engine.Apply(t.Context(), ids, capsScan, inputplan.KeyF5)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ScanCode != capsScan {
		t.Fatalf("plan scancode = %#x; want %#x", plan.ScanCode, capsScan)
	}
	if f.k.table["event1"] != inputplan.KeyF5 || f.k.table["event2"] != inputplan.KeyF5 {
		t.Fatalf("table = %v; want both nodes on F5", f.k.table)
	}
	if err := engine.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.k.table["event1"] != inputplan.KeyCapsLock || f.k.table["event2"] != inputplan.KeyCapsLock {
		t.Fatalf("table = %v; want both nodes restored", f.k.table)
	}
}

func TestRefusedCallsMentionTheNode(t *testing.T) {
	f := openFixture(t)
	_, err := f.tr.Read(t.Context(), "event9", capsScan)
	if !strings.Contains(err.Error(), "event9") {
		t.Fatalf("error %q does not name the refused identity", err)
	}
}
