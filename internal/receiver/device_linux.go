package receiver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
)

const (
	busUSB         = 3
	vendorID       = 0x258a
	productID      = 0x0150
	descriptorSize = 418
	// FF02:0002 application collection, report 0x13, 19 bytes in and out,
	// no Feature. The rest of the interface has unrelated collections.
	receiverCollection = "\x06\x02\xff\x09\x02\xa1\x01\x85\x13\x15\x00\x26\xff\x00" +
		"\x75\x08\x95\x13\x09\x02\x81\x00\x09\x02\x91\x00\xc0"
)

var nodeName = regexp.MustCompile(`^hidraw[0-9]+$`)

var ErrAbsent = errors.New("no compatible receiver interface found")

type candidate struct {
	node, instance string
}

// ReadStatus opens only the confirmed receiver interface. Hidraw requires
// write permission to send queries; no settings can be written by this API.
func ReadStatus(ctx context.Context) (status keyz.Status, err error) {
	err = withReceiver(ctx, func(device linuxDevice) error {
		profile, err := readStableProfile(ctx, device)
		if err != nil {
			return err
		}
		status, err = profile.Status()
		return err
	})
	return status, err
}

// Diagnose reads the profile, keys, macros, colors and power status. On
// failure, it also returns the blocks already read.
func Diagnose(ctx context.Context) (diagnosis Diagnosis, err error) {
	err = withReceiver(ctx, func(device linuxDevice) error {
		diagnosis, err = diagnose(ctx, device)
		return err
	})
	return diagnosis, err
}

func withReceiver(ctx context.Context, use func(linuxDevice) error) (err error) {
	if err := hidpolicy.Check(hidpolicy.Read); err != nil {
		return err
	}
	target, err := discover(ctx, "/sys/class/hidraw")
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fd, err := unix.Open(target.node, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("receiver hidraw open: %w", err)
	}
	defer func() { err = errors.Join(err, unix.Close(fd)) }()
	if err := validateNode(fd, target); err != nil {
		return err
	}
	return use(linuxDevice(fd))
}

func discover(ctx context.Context, root string) (candidate, error) {
	if err := ctx.Err(); err != nil {
		return candidate{}, err
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return candidate{}, fmt.Errorf("receiver discovery: %w", err)
	}
	var target candidate
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return candidate{}, err
		}
		name := entry.Name()
		if !nodeName.MatchString(name) {
			continue
		}
		instance, descriptor, err := inspect(filepath.Join(root, name, "device"))
		if errors.Is(err, os.ErrNotExist) {
			continue // Unplugged while enumerating.
		}
		if err != nil {
			return candidate{}, fmt.Errorf("receiver sysfs discovery: %w", err)
		}
		if descriptor == nil {
			continue
		}
		if target.node != "" {
			return candidate{}, errors.New("multiple receiver interfaces; connect only one compatible receiver")
		}
		target = candidate{node: filepath.Join("/dev", name), instance: instance}
	}
	if target.node == "" {
		return candidate{}, ErrAbsent
	}
	return target, nil
}

// A nil descriptor means that the sysfs device does not match.
func inspect(device string) (string, []byte, error) {
	instance, err := filepath.EvalSymlinks(device)
	if err != nil {
		return "", nil, err
	}
	uevent, err := os.ReadFile(filepath.Join(instance, "uevent"))
	if err != nil {
		return "", nil, err
	}
	id := fmt.Sprintf("HID_ID=%04X:%08X:%08X", busUSB, vendorID, productID)
	if !slices.Contains(strings.Split(string(uevent), "\n"), id) {
		return "", nil, nil
	}
	iface, err := os.ReadFile(filepath.Join(filepath.Dir(instance), "bInterfaceNumber"))
	if err != nil || strings.TrimSpace(string(iface)) != "01" {
		return "", nil, err
	}
	descriptor, err := os.ReadFile(filepath.Join(instance, "report_descriptor"))
	if err != nil || !matchesDescriptor(descriptor) {
		return "", nil, err
	}
	return instance, descriptor, nil
}

func matchesDescriptor(descriptor []byte) bool {
	if len(descriptor) != descriptorSize {
		return false
	}
	// Match the exact collection only at a top-level HID item boundary.
	found, depth := false, 0
	var currentID byte
	var savedIDs []byte
	for len(descriptor) > 0 {
		if depth == 0 && bytes.HasPrefix(descriptor, []byte(receiverCollection)) {
			if found {
				return false
			}
			found = true
			currentID = reportID // Report ID is global, not collection-local.
			descriptor = descriptor[len(receiverCollection):]
			continue
		}
		tag := descriptor[0]
		size := int(tag & 3)
		if size == 3 {
			size = 4
		}
		if len(descriptor) <= size || tag == 0xfe {
			return false
		}
		switch tag &^ 3 {
		case 0xa0: // Collection
			depth++
		case 0xc0: // End Collection
			depth--
		case 0x84: // Report ID; 0x13 must not be defined elsewhere.
			if size != 1 || descriptor[1] == reportID {
				return false
			}
			currentID = descriptor[1]
		case 0xa4: // Push global state
			savedIDs = append(savedIDs, currentID)
		case 0xb4: // Pop global state
			if len(savedIDs) == 0 {
				return false
			}
			currentID = savedIDs[len(savedIDs)-1]
			savedIDs = savedIDs[:len(savedIDs)-1]
		case 0x80, 0x90, 0xb0: // Input, Output, Feature
			if currentID == reportID {
				return false
			}
		}
		if depth < 0 {
			return false
		}
		descriptor = descriptor[1+size:]
	}
	return found && depth == 0 && len(savedIDs) == 0
}

func validateNode(fd int, target candidate) error {
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return fmt.Errorf("receiver node stat: %w", err)
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFCHR {
		return errors.New("receiver node is not a character device")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("exclusive receiver lock (close other clients): %w", err)
	}
	id, err := unix.IoctlHIDGetRawInfo(fd)
	if err != nil {
		return fmt.Errorf("kernel receiver identity: %w", err)
	}
	if id.Bustype != busUSB || id.Vendor != vendorID || id.Product != productID {
		return errors.New("opened node is not the expected USB receiver")
	}
	device := fmt.Sprintf("/sys/dev/char/%d:%d/device", unix.Major(uint64(stat.Rdev)), unix.Minor(uint64(stat.Rdev)))
	instance, descriptor, err := inspect(device)
	if err != nil {
		return fmt.Errorf("opened receiver sysfs validation: %w", err)
	}
	if instance != target.instance {
		return errors.New("opened receiver instance or interface differs from discovery")
	}
	size, err := unix.IoctlGetInt(fd, unix.HIDIOCGRDESCSIZE)
	if err != nil {
		return fmt.Errorf("kernel receiver descriptor size: %w", err)
	}
	if size != descriptorSize {
		return errors.New("unexpected kernel receiver descriptor size")
	}
	raw := unix.HIDRawReportDescriptor{Size: descriptorSize}
	if err := unix.IoctlHIDGetDesc(fd, &raw); err != nil {
		return fmt.Errorf("kernel receiver descriptor: %w", err)
	}
	if !bytes.Equal(raw.Value[:descriptorSize], descriptor) {
		return errors.New("kernel receiver descriptor differs from sysfs")
	}
	return nil
}

type linuxDevice int

func (d linuxDevice) send(ctx context.Context, report Frame) error {
	if !slices.Contains(readRequests, report) {
		return errors.New("unexpected receiver request")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// hidraw output may use synchronous USB control when interrupt OUT is
	// unavailable. The kernel owns that transfer's timeout once it starts.
	n, err := unix.Write(int(d), report[:])
	if err != nil {
		return fmt.Errorf("receiver output: %w", err)
	}
	if n != len(report) {
		return fmt.Errorf("receiver output: %w", io.ErrShortWrite)
	}
	return ctx.Err()
}

func (d linuxDevice) receive(ctx context.Context) (Frame, error) {
	if err := d.waitForInput(ctx); err != nil {
		return Frame{}, err
	}
	// One extra byte detects oversized reports despite hidraw truncation.
	var buf [len(Frame{}) + 1]byte
	defer clear(buf[:])
	n, err := unix.Read(int(d), buf[:])
	if err != nil {
		return Frame{}, fmt.Errorf("receiver input: %w", err)
	}
	if n == 0 {
		return Frame{}, io.EOF
	}
	if buf[0] != reportID {
		return Frame{}, errUnrelatedReport
	}
	if n != len(Frame{}) {
		return Frame{}, errors.New("unexpected receiver report length")
	}
	return Frame(buf[:len(Frame{})]), nil
}

func (d linuxDevice) queued() (bool, error) {
	poll := []unix.PollFd{{Fd: int32(d), Events: unix.POLLIN}}
	n, err := unix.Ppoll(poll, &unix.Timespec{}, nil)
	if err != nil {
		return false, fmt.Errorf("receiver input check: %w", err)
	}
	return n > 0, nil
}

func (d linuxDevice) waitForInput(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return errors.New("receiver input requires a deadline")
	}
	poll := []unix.PollFd{{Fd: int32(d), Events: unix.POLLIN}}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return context.DeadlineExceeded
		}
		// Cap each wait so cancellation can be observed before the deadline.
		timeout := unix.NsecToTimespec(min(remaining, 100*time.Millisecond).Nanoseconds())
		_, err := unix.Ppoll(poll, &timeout, nil)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return fmt.Errorf("receiver input wait: %w", err)
		}
		if poll[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			return errors.New("receiver disconnected or unavailable")
		}
		if poll[0].Revents&unix.POLLIN != 0 {
			return ctx.Err()
		}
	}
}
