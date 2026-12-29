package keyz

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
)

const (
	keySlots         = 128
	actionSize       = 4
	ReadableKeys     = 63
	readableSize     = ReadableKeys * actionSize
	keymapReadHeader = "\x09\x83\x00\x00\x01\x00\xfc\x00"
	// Writes take the whole layer although only its first 252 bytes can be read.
	keymapWriteHeader = "\x09\x03\x00\x00\x01\x00\x00\x02"
	macroReadHeader   = "\x09\x85\x00\x00\x01\x00\xfc\x00"
	macroWriteHeader  = "\x09\x05\x00\x00\x01\x00\xfc\x00"

	fnSlot         = 59
	knobSlot       = 108
	firstModifier  = Usage(0xe0)
	lastModifier   = Usage(0xe7)
	maxMacroDelay  = 0xfffff
	maxMacroCycles = 255
)

// Usage is a HID keyboard usage, independent of any layout or legend.
type Usage byte

// Action is what one key does, as stored by the keyboard.
type Action [actionSize]byte

// KeyPrefix and MacroBlock are the only parts the keyboard lets us read back.
type KeyPrefix [readableSize]byte
type MacroBlock [readableSize]byte

// Keymap is the complete base layer.
type Keymap [keySlots * actionSize]byte

// factoryUsages holds, per slot, the default key of the base layer. Fn, the
// knob and the final marker are not ordinary usages and are set by FactoryKeymap.
var factoryUsages = [...]Usage{
	0x29, 0x35, 0x2b, 0x39, 0xe1, 0xe0,
	0x3a, 0x1e, 0x14, 0x04, 0x64, 0xe3,
	0x3b, 0x1f, 0x1a, 0x16, 0x1d, 0xe2,
	0x3c, 0x20, 0x08, 0x07, 0x1b, 0x00,
	0x3d, 0x21, 0x15, 0x09, 0x06, 0x00,
	0x3e, 0x22, 0x17, 0x0a, 0x19, 0x2c,
	0x3f, 0x23, 0x1c, 0x0b, 0x05, 0x00,
	0x40, 0x24, 0x18, 0x0d, 0x11, 0x00,
	0x41, 0x25, 0x0c, 0x0e, 0x10, 0xe6,
	0x42, 0x26, 0x12, 0x0f, 0x36, 0x00,
	0x43, 0x27, 0x13, 0x33, 0x37, 0xe4,
	0x44, 0x2d, 0x2f, 0x34, 0x38, 0x00,
	0x45, 0x2e, 0x30, 0x31, 0x00, 0x00,
	0x4c, 0x2a, 0x00, 0x28, 0xe5, 0x50,
	0x00, 0x00, 0x00, 0x00, 0x52, 0x51,
	0x49, 0x53, 0x5f, 0x5c, 0x59, 0x4f,
	0x4d, 0x54, 0x60, 0x5d, 0x5a, 0x62,
	0x00, 0x55, 0x61, 0x5e, 0x5b, 0x63,
	0x00, 0x56, 0x57, 0x00, 0x58, 0x00,
}

func FactoryKeymap() Keymap {
	var layer Keymap
	for slot, usage := range factoryUsages {
		layer.set(slot, KeyAction(usage))
	}
	layer.set(fnSlot, Action{0: 0x0d})
	layer.set(knobSlot, Action{0: 0x07, 3: 0x28})
	layer.set(keySlots-1, Action{2: 0x5a, 3: 0xa5})
	return layer
}

// KeyAction presses one key. Modifiers are stored as a bit mask.
func KeyAction(usage Usage) Action {
	if usage >= firstModifier && usage <= lastModifier {
		return Action{1: 1 << (usage - firstModifier)}
	}
	return Action{3: byte(usage)}
}

// MacroAction plays the macro at index, in the order given to EncodeMacros.
func MacroAction(index, cycles int) (Action, error) {
	if index < 0 || index >= readableSize/actionSize || cycles < 1 || cycles > maxMacroCycles {
		return Action{}, errors.New("macro index or cycle count out of range")
	}
	return Action{0x03, 0x01, byte(cycles), byte(index)}, nil
}

func (k *Keymap) set(slot int, action Action) { copy(k[slot*actionSize:], action[:]) }

// Assignable reports whether the setting of a diagram key can be read back.
// Matrix slots and LED indices are the same.
func Assignable(id KeyID) bool {
	slot, known := keyLEDs[id]
	return known && slot < ReadableKeys && slot != fnSlot
}

// DiagramUsages yields the factory key of every diagram key except Fn.
func DiagramUsages() iter.Seq2[KeyID, Usage] {
	return func(yield func(KeyID, Usage) bool) {
		for id, slot := range keyLEDs {
			if slot != fnSlot && !yield(id, factoryUsages[slot]) {
				return
			}
		}
	}
}

// Assign changes one key. Keys which cannot be read back are refused.
func (k *Keymap) Assign(id KeyID, action Action) error {
	if !Assignable(id) {
		return fmt.Errorf("key %q cannot be assigned: its setting cannot be verified", id)
	}
	k.set(int(keyLEDs[id]), action)
	return nil
}

func (k Keymap) Prefix() KeyPrefix { return KeyPrefix(k[:readableSize]) }

// WithPrefix completes what was read with the slots of k that cannot be.
func (k Keymap) WithPrefix(prefix KeyPrefix) Keymap {
	copy(k[:], prefix[:])
	return k
}

// Changed lists the assignable keys that differ from the factory layer.
func (p KeyPrefix) Changed() []KeyID {
	factory := FactoryKeymap()
	changed := []KeyID{}
	for id, slot := range keyLEDs {
		at := int(slot) * actionSize
		if slot >= ReadableKeys || bytes.Equal(p[at:at+actionSize], factory[at:at+actionSize]) {
			continue
		}
		changed = append(changed, id)
	}
	return changed
}

func KeymapQuery() Query { return Query{request(keymapReadHeader)} }
func MacroQuery() Query  { return Query{request(macroReadHeader)} }

func ParseKeymap(reply []byte) (KeyPrefix, error) {
	block, err := parseBlock(keymapReadHeader, reply)
	return KeyPrefix(block), err
}

func ParseMacros(reply []byte) (MacroBlock, error) {
	block, err := parseBlock(macroReadHeader, reply)
	return MacroBlock(block), err
}

func parseBlock(header string, reply []byte) (block [readableSize]byte, err error) {
	if len(reply) != len(header)+len(block) || !bytes.HasPrefix(reply, []byte(header)) {
		return block, fmt.Errorf("incomplete or unexpected key reply (%d bytes)", len(reply))
	}
	return [readableSize]byte(reply[len(header):]), nil
}

func (k Keymap) Report() Report {
	report := request(keymapWriteHeader)
	copy(report[len(keymapWriteHeader):], k[:])
	return report
}

func (m MacroBlock) Report() Report {
	report := request(macroWriteHeader)
	copy(report[len(macroWriteHeader):], m[:])
	return report
}

// IsKeysWrite reports whether report is exactly a macro block or a base layer whose
// slots which cannot be read back are the factory ones.
func IsKeysWrite(report Report) bool {
	macros := MacroBlock(report[len(macroWriteHeader):])
	layer := Keymap(report[len(keymapWriteHeader):])
	return report == macros.Report() ||
		report == FactoryKeymap().WithPrefix(layer.Prefix()).Report()
}

// MacroStep is one transition followed by a delay in milliseconds.
type MacroStep struct {
	Usage   Usage
	Release bool
	Delay   uint32
}

// EncodeMacros builds the directory followed by each macro. Everything must fit
// in the part that can be read back.
func EncodeMacros(macros [][]MacroStep) (MacroBlock, error) {
	var block MacroBlock
	var body []byte
	directory := make([]byte, 0, len(macros)*actionSize)
	for _, steps := range macros {
		start := len(body)
		// The OEM format starts with a UTF-16 name; a one-letter name is enough.
		body = append(body, 2, 'M', 0)
		for _, step := range steps {
			if step.Usage == 0 || step.Delay > maxMacroDelay {
				return block, errors.New("unsupported macro step")
			}
			body = append(body, step.encode()...)
		}
		directory = binary.LittleEndian.AppendUint16(directory, uint16(len(macros)*actionSize+start))
		directory = binary.LittleEndian.AppendUint16(directory, uint16(len(body)-start))
	}
	if size := len(directory) + len(body); size > len(block) {
		return block, fmt.Errorf("macros need %d bytes; only %d can be verified", size, len(block))
	}
	copy(block[copy(block[:], directory):], body)
	return block, nil
}

func (s MacroStep) encode() []byte {
	first := byte(s.Delay >> 16)
	if s.Usage >= firstModifier && s.Usage <= lastModifier {
		first |= 0x10
	}
	if s.Release {
		first |= 0x80
	}
	return []byte{first, byte(s.Delay >> 8), byte(s.Delay), byte(s.Usage)}
}
