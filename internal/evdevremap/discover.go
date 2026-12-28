package evdevremap

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"keyz-elite-400/internal/inputplan"
)

var nodeName = regexp.MustCompile(`^event[0-9]+$`)

type candidate struct {
	name      string
	instance  string
	usbParent string
	device    deviceNumber
	inode     uint64
}

// deviceNumber is the Linux major:minor identity exposed by sysfs.
type deviceNumber string

// PreflightNodes lists sysfs candidates only. It does not open evdev nodes
// or prove that their kernel identity, keymap or access rights are valid.
func PreflightNodes(ctx context.Context) ([2]inputplan.InterfaceID, error) {
	return preflightNodes(ctx, "/sys/class/input")
}

func preflightNodes(ctx context.Context, sysRoot string) ([2]inputplan.InterfaceID, error) {
	var nodes [2]inputplan.InterfaceID
	pair, err := discoverPair(ctx, sysRoot)
	if err != nil {
		return nodes, err
	}
	for i, node := range pair {
		if err := node.verify(sysRoot); err != nil {
			return [2]inputplan.InterfaceID{}, err
		}
		nodes[i] = inputplan.InterfaceID(node.name)
	}
	return nodes, ctx.Err()
}

// discoverPair selects exactly two keyboard nodes of one verified USB
// instance. Every decision comes from sysfs rules; no path is ever chosen
// by the caller.
func discoverPair(ctx context.Context, sysRoot string) ([2]candidate, error) {
	var pair [2]candidate
	entries, err := os.ReadDir(sysRoot)
	if err != nil {
		return pair, fmt.Errorf("evdev discovery: %w", err)
	}
	var found []candidate
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return pair, err
		}
		if !nodeName.MatchString(entry.Name()) {
			continue
		}
		c, ok, err := inspectNode(sysRoot, entry.Name(), true)
		if errors.Is(err, fs.ErrNotExist) {
			continue // Unplugged while enumerating.
		}
		if err != nil {
			return pair, fmt.Errorf("evdev sysfs discovery: %w", err)
		}
		if ok {
			found = append(found, c)
		}
	}
	if len(found) != len(pair) {
		return pair, fmt.Errorf("%w: %d keyboard nodes under %s", ErrPair, len(found), sysRoot)
	}
	if found[0].usbParent != found[1].usbParent || found[0].instance == found[1].instance {
		return pair, fmt.Errorf("%w: nodes do not share one USB parent", ErrPair)
	}
	return [2]candidate{found[0], found[1]}, nil
}

// A false result without error means the node is not part of the target
// keyboard: foreign vendor, not USB-attached, or without the required keys
// in its bitmap. Recovery may omit Caps Lock when identity is checked separately.
func inspectNode(sysRoot, name string, requireCapsLock bool) (candidate, bool, error) {
	instance, err := currentInstance(sysRoot, name)
	if err != nil {
		return candidate{}, false, err
	}
	parent, ok, err := usbParent(instance)
	if err != nil || !ok {
		return candidate{}, false, err
	}
	for _, bit := range []uint{uint(inputplan.KeyCapsLock), uint(inputplan.KeyF5)} {
		if bit == uint(inputplan.KeyCapsLock) && !requireCapsLock {
			continue
		}
		supported, err := bitmapHas(filepath.Join(instance, "capabilities", "key"), bit)
		if err != nil {
			return candidate{}, false, err
		}
		if !supported {
			return candidate{}, false, nil
		}
	}
	data, err := os.ReadFile(filepath.Join(sysRoot, name, "dev"))
	if err != nil {
		return candidate{}, false, err
	}
	inode, err := instanceInode(instance)
	if err != nil {
		return candidate{}, false, err
	}
	return candidate{name: name, instance: instance, usbParent: parent, device: deviceNumber(strings.TrimSpace(string(data))), inode: inode}, true, nil
}

func instanceInode(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Ino == 0 {
		return 0, ErrInstance
	}
	return stat.Ino, nil
}

// usbParent walks up from an input device to the nearest directory holding
// idVendor and idProduct. It stops at the first USB device found, so a hub
// above the keyboard can never satisfy the check.
func usbParent(dir string) (string, bool, error) {
	for range maxUSBWalk {
		vendor, err := readHexID(filepath.Join(dir, "idVendor"))
		if errors.Is(err, fs.ErrNotExist) {
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
			continue
		}
		if err != nil {
			return "", false, err
		}
		product, err := readHexID(filepath.Join(dir, "idProduct"))
		if err != nil {
			return "", false, err
		}
		if vendor == vendorID && product == productID {
			return dir, true, nil
		}
		return "", false, nil
	}
	return "", false, nil
}

func readHexID(path string) (uint16, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(data)), 16, 16)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return uint16(value), nil
}

// bitmapHas reads a sysfs capability bitmap: 64-bit words printed from the
// highest to the lowest, each as lowercase hexadecimal without padding, so
// word zero is the last field and bit N sits in bit N%64 of it.
func bitmapHas(path string, bit uint) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	fields := strings.Fields(string(data))
	index := len(fields) - 1 - int(bit/64)
	if index < 0 {
		return false, nil
	}
	value, err := strconv.ParseUint(fields[index], 16, 64)
	if err != nil {
		return false, fmt.Errorf("%s: invalid key bitmap: %w", path, err)
	}
	return value&(uint64(1)<<(bit%64)) != 0, nil
}
