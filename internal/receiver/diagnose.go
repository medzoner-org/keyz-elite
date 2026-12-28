package receiver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"keyz-elite-400/internal/keyz"
)

const (
	linkOp   = 0x07
	keysOp   = 0x41
	colorsOp = 0x42
	macrosOp = 0x43
	powerOp  = 0x4a
	noticeOp = 0x0a // Sent by the receiver on its own, such as link changes.

	blockWindow = 5 * time.Second
	quietWindow = 100 * time.Millisecond
	// The keyboard can stream media reports; time windows are the real limit.
	maxNoisyReports = 1024
	errorFlag       = 0x80
	actionSize      = 4
)

// readRequests are the only requests the transport accepts. The OEM driver
// uses opcodes without the 0x40 bit, except the first two, to change settings.
var readRequests = []Frame{
	identityQuery(), query(linkOp),
	ProfileQuery(), query(keysOp), query(colorsOp), query(macrosOp), query(powerOp),
}

// blocks are read in this order. The size is the one used by the OEM driver.
// Power comes last: that driver hides the battery level for this model.
var blocks = []struct {
	name     string
	op       byte
	size     int
	describe func(*Diagnosis, []byte)
}{
	{"profile", profileOp, len(keyz.Profile{}), (*Diagnosis).describeProfile},
	{"keys", keysOp, len(keyz.Keymap{}), (*Diagnosis).describeKeys},
	{"macros", macrosOp, 512, (*Diagnosis).describeMacros},
	{"colors", colorsOp, 378, nil},
	{"power", powerOp, 2, (*Diagnosis).describePower},
}

// Block tells whether a setting can be read completely and reproducibly.
// Received has one size per read, partial for the last one if TimedOut. Replies carry no transaction
// number: Matching means that both had the same content, not that it is fresh.
// Flagged replies have the bit which makes the OEM driver ignore them.
type Block struct {
	Name     string `json:"name"`
	Expected int    `json:"expected_bytes"`
	Received []int  `json:"received_bytes"`
	Matching bool   `json:"matching"`
	Flagged  bool   `json:"flagged"`
	TimedOut bool   `json:"timed_out,omitempty"`
}

// Diagnosis carries no raw report. Interpreted fields are only present when
// their block is complete, matching and not flagged.
type Diagnosis struct {
	Blocks       []Block             `json:"blocks"`
	Power        *keyz.PowerSettings `json:"power_settings,omitempty"`
	ChangedSlots []int               `json:"changed_key_slots,omitzero"`
	MacrosStored *bool               `json:"macros_stored,omitempty"`
	Battery      *Battery            `json:"battery_unverified,omitempty"`
}

// Battery holds the two bytes logged as "ReadPower" by the OEM driver. Their
// meaning is not confirmed on this keyboard.
type Battery struct {
	Level byte `json:"level"`
	State byte `json:"state"`
}

func (d *Diagnosis) describeProfile(data []byte) {
	settings, err := keyz.Profile(data).PowerSettings()
	if err != nil {
		return
	}
	d.Power = &settings
}

func (d *Diagnosis) describeKeys(data []byte) {
	factory := keyz.FactoryKeymap()
	d.ChangedSlots = []int{}
	for at := 0; at < len(factory); at += actionSize {
		if !bytes.Equal(data[at:at+actionSize], factory[at:at+actionSize]) {
			d.ChangedSlots = append(d.ChangedSlots, at/actionSize)
		}
	}
}

func (d *Diagnosis) describeMacros(data []byte) {
	stored := slices.ContainsFunc(data, func(b byte) bool { return b != 0 })
	d.MacrosStored = &stored
}

func (d *Diagnosis) describePower(data []byte) {
	d.Battery = &Battery{Level: data[0], State: data[1]}
}

// diagnose does not read the lighting palette (0x49), whose size is uncertain. It
// continues after an incomplete reply, whose late fragments have another opcode,
// but stops at any other failure. Blocks read until then are still returned.
func diagnose(ctx context.Context, device queuedTransport) (Diagnosis, error) {
	diagnosis := Diagnosis{Blocks: []Block{}}
	identity, err := readBlock(ctx, device, identityOp, len(psd2))
	if err != nil {
		return diagnosis, fmt.Errorf("receiver identification: %w", err)
	}
	if identity.fragments != 1 || string(identity.data) != psd2 {
		return diagnosis, errors.New("receiver Psd2 signature not confirmed")
	}
	link, err := readBlock(ctx, device, linkOp, 1)
	if err != nil {
		return diagnosis, fmt.Errorf("receiver link: %w", err)
	}
	if len(link.data) != 1 || link.data[0] == 0 {
		return diagnosis, errors.New("the keyboard is asleep or not connected to the receiver")
	}
	var timeouts error
	for _, block := range blocks {
		result, data, err := readTwice(ctx, device, block.op, block.size)
		result.Name = block.name
		if len(result.Received) > 0 {
			diagnosis.Blocks = append(diagnosis.Blocks, result)
		}
		if err != nil {
			err = fmt.Errorf("receiver %s: %w", block.name, err)
		}
		if err != nil && !result.TimedOut {
			return diagnosis, errors.Join(timeouts, err)
		}
		timeouts = errors.Join(timeouts, err)
		if result.Matching && !result.Flagged && len(data) == block.size && block.describe != nil {
			block.describe(&diagnosis, data)
		}
	}
	return diagnosis, timeouts
}

// readTwice does not repeat a request which was not fully answered.
func readTwice(ctx context.Context, device queuedTransport, op byte, size int) (Block, []byte, error) {
	result := Block{Expected: size}
	var replies [2]blockReply
	for i := range replies {
		reply, err := readBlock(ctx, device, op, size)
		result.TimedOut = errors.Is(err, errIncompleteReply) && ctx.Err() == nil
		if err != nil && !result.TimedOut {
			return result, nil, err
		}
		replies[i] = reply
		result.Received = append(result.Received, len(reply.data))
		result.Flagged = result.Flagged || reply.flagged
		if err != nil {
			return result, nil, err
		}
	}
	result.Matching = bytes.Equal(replies[0].data, replies[1].data)
	return result, replies[0].data, nil
}

// errIncompleteReply means that the request was sent, but not fully answered.
var errIncompleteReply = errors.New("incomplete receiver reply")

// queuedTransport also tells, without waiting, whether a report is queued.
type queuedTransport interface {
	transport
	queued() (bool, error)
}

type blockReply struct {
	data      []byte
	fragments int
	flagged   bool
}

// readBlock returns what the receiver sends, which can be shorter than size. On
// failure, it returns the fragments already received.
func readBlock(ctx context.Context, device queuedTransport, op byte, size int) (blockReply, error) {
	if err := waitForQuiet(ctx, device); err != nil {
		return blockReply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, blockWindow)
	defer cancel()
	if err := device.send(ctx, query(op)); err != nil {
		return blockReply{}, err
	}
	var block blockReply
	index, count := 0, 0
	for range maxNoisyReports {
		reply, err := device.receive(ctx)
		if errors.Is(err, errUnrelatedReport) || err == nil && reply[1] == noticeOp {
			continue
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return block, fmt.Errorf("%w: %w", errIncompleteReply, err)
		}
		if err != nil {
			return block, err
		}
		if index == 0 {
			count = int(reply[2] &^ errorFlag)
		}
		length := int(reply[4] & 0xf)
		if reply[1] != op || int(reply[2]&^errorFlag) != count || int(reply[3]) != index ||
			index >= count || length > payloadSize || len(block.data)+length > size {
			return blockReply{}, fmt.Errorf("unexpected receiver fragment at index %d", index)
		}
		block.data = append(block.data, reply[5:5+length]...)
		block.flagged = block.flagged || reply[2]&errorFlag != 0
		index++
		if index == count {
			block.fragments = count
			return block, ctx.Err()
		}
	}
	return blockReply{}, errors.New("receiver report limit reached")
}

// waitForQuiet refuses replies which are already late before a new request. One
// arriving after that request cannot be told apart if the opcode is the same.
// Unrelated reports do not extend the window. A report can be queued just as it
// ends, so the queue is then emptied before sending.
func waitForQuiet(ctx context.Context, device queuedTransport) error {
	quiet, cancel := context.WithTimeout(ctx, quietWindow)
	defer cancel()
	for range maxNoisyReports {
		reply, err := device.receive(quiet)
		if errors.Is(err, context.DeadlineExceeded) {
			if err := ctx.Err(); err != nil {
				return err
			}
			queued, queueErr := device.queued()
			if queueErr != nil || !queued {
				return queueErr
			}
			reply, err = receiveWithin(ctx, device, quietWindow)
		}
		if errors.Is(err, errUnrelatedReport) || err == nil && reply[1] == noticeOp {
			continue
		}
		if err != nil {
			return err
		}
		return errors.New("late receiver reply before a new request")
	}
	return errors.New("receiver report limit reached")
}

func receiveWithin(ctx context.Context, device transport, window time.Duration) (Frame, error) {
	ctx, cancel := context.WithTimeout(ctx, window)
	defer cancel()
	return device.receive(ctx)
}
