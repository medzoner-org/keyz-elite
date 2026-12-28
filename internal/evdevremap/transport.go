package evdevremap

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

type node struct {
	candidate
	fd int
}

// Transport exposes only evdev keymap-table operations for the verified
// pair. The engine serializes calls; the transport itself holds no lock.
type Transport struct {
	sysRoot string
	kernel  kernel
	nodes   [2]node
	access  nodeAccess
}

var _ remap.Transport = (*Transport)(nil)

// openTransport is deliberately unexported: until a separate decision
// (ADR 0003), nothing can activate this adapter from outside the package.
func openTransport(ctx context.Context, k kernel, sysRoot, devRoot string) (*Transport, error) {
	return openPair(ctx, k, sysRoot, devRoot, remapAccess)
}

func openPair(ctx context.Context, k kernel, sysRoot, devRoot string, access nodeAccess) (*Transport, error) {
	pair, err := discoverPair(ctx, sysRoot)
	if err != nil {
		return nil, err
	}
	return openCandidates(ctx, k, sysRoot, devRoot, access, pair)
}

func openCandidates(ctx context.Context, k kernel, sysRoot, devRoot string, access nodeAccess, pair [2]candidate) (*Transport, error) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return nil, errors.New("evdev keymap ioctls are only supported on amd64 and arm64")
	}
	t := &Transport{sysRoot: sysRoot, kernel: k, access: access}
	t.nodes[0].fd, t.nodes[1].fd = -1, -1
	for i, c := range pair {
		if err := ctx.Err(); err != nil {
			return nil, errors.Join(t.Close(), err)
		}
		fd, err := k.open(filepath.Join(devRoot, c.name), c.device, access)
		if err != nil {
			return nil, errors.Join(t.Close(), fmt.Errorf("%s: %w", c.name, err))
		}
		t.nodes[i] = node{candidate: c, fd: fd}
		if err := t.verifyAtOpen(i); err != nil {
			return nil, errors.Join(t.Close(), err)
		}
	}
	return t, nil
}

// verifyAtOpen re-checks the identity captured during discovery: the
// kernel must confirm the USB identity of the descriptor, and the sysfs
// instance must not have changed while the pair was opened.
func (t *Transport) verifyAtOpen(i int) error {
	n := &t.nodes[i]
	if err := openIdentity(t.kernel, n.fd); err != nil {
		return fmt.Errorf("%s: %w", n.name, err)
	}
	return n.verify(t.sysRoot)
}

func (t *Transport) Close() error {
	if t.kernel == nil {
		return nil
	}
	var result error
	for i := range t.nodes {
		if t.nodes[i].fd < 0 {
			continue
		}
		result = errors.Join(result, t.kernel.close(t.nodes[i].fd))
		t.nodes[i].fd = -1
	}
	return result
}

// node accepts only the verified node names: an identity is never a path
// and never selects another device.
func (t *Transport) node(id inputplan.InterfaceID) (*node, error) {
	if t.kernel == nil {
		return nil, ErrClosed
	}
	for i := range t.nodes {
		n := &t.nodes[i]
		if string(id) != n.name {
			continue
		}
		if n.fd < 0 {
			return nil, ErrClosed
		}
		return n, nil
	}
	return nil, fmt.Errorf("%q: %w", id, ErrScope)
}

// verify invalidates the node when the device is disconnected or when the
// name now designates another instance.
func (n candidate) verify(sysRoot string) error {
	instance, err := currentInstance(sysRoot, n.name)
	if err != nil {
		return fmt.Errorf("%s: %w: %w", n.name, ErrDisconnected, err)
	}
	if instance != n.instance {
		return fmt.Errorf("%s: %w", n.name, ErrInstance)
	}
	inode, err := instanceInode(instance)
	if err != nil {
		return fmt.Errorf("%s: %w: %w", n.name, ErrInstance, err)
	}
	if inode != n.inode {
		return fmt.Errorf("%s: %w", n.name, ErrInstance)
	}
	return nil
}

// Read returns the current table value for the Caps Lock scancode. It
// observes only: an unexpected value is reported to the caller rather than
// hidden, so the engine can surface a conflict.
func (t *Transport) Read(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode) (inputplan.KeyCode, error) {
	ctx, cancel := bound(ctx)
	defer cancel()
	if !allowedScan(scan) {
		return 0, fmt.Errorf("scancode %d: %w", scan, ErrScope)
	}
	n, err := t.node(id)
	if err != nil {
		return 0, err
	}
	if err := n.verify(t.sysRoot); err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	code, err := getKeycode(t.kernel, n.fd, scan)
	if err != nil {
		return 0, err
	}
	return code, ctx.Err()
}

// Check confirms the requested code is within scope for the current table
// value using EVIOCGKEYCODE_V2 only. It issues no EVIOCSKEYCODE_V2: no
// mutation happens here, and a success still cannot prove that a later
// write would be accepted.
func (t *Transport) Check(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode) error {
	ctx, cancel := bound(ctx)
	defer cancel()
	if err := checkScope(scan, target); err != nil {
		return err
	}
	n, err := t.node(id)
	if err != nil {
		return err
	}
	if err := n.verify(t.sysRoot); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := getKeycode(t.kernel, n.fd, scan)
	if err != nil {
		return err
	}
	if !allowedCode(current) {
		return fmt.Errorf("%s: current code %d: %w", id, current, remap.ErrConflict)
	}
	return ctx.Err()
}

// Write sets the Caps Lock scancode to the other documented code, after
// re-reading the current value. The engine re-reads again to confirm.
func (t *Transport) Write(ctx context.Context, id inputplan.InterfaceID, scan inputplan.ScanCode, target inputplan.KeyCode) error {
	if t.kernel != nil && t.access != remapAccess {
		return ErrReadOnly
	}
	ctx, cancel := bound(ctx)
	defer cancel()
	if err := checkScope(scan, target); err != nil {
		return err
	}
	n, err := t.node(id)
	if err != nil {
		return err
	}
	if err := n.verify(t.sysRoot); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := getKeycode(t.kernel, n.fd, scan)
	if err != nil {
		return err
	}
	if !allowedCode(current) {
		return fmt.Errorf("%s: current code %d: %w", id, current, remap.ErrConflict)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := setKeycode(t.kernel, n.fd, scan, target); err != nil {
		return err
	}
	return ctx.Err()
}

func checkScope(scan inputplan.ScanCode, target inputplan.KeyCode) error {
	if !allowedScan(scan) {
		return fmt.Errorf("scancode %d: %w", scan, ErrScope)
	}
	if !allowedCode(target) {
		return fmt.Errorf("target %d: %w", target, ErrScope)
	}
	return nil
}
