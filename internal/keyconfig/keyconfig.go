// Package keyconfig decodes the portable description of keys and macros run by
// the keyboard, and converts it for the engine. It never opens a device.
package keyconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/macrolibrary"
)

const (
	Format   = "keyz-keys-v1"
	MaxBytes = 64 << 10
)

// target is either another key or one of the document's macros.
type target struct {
	Key   inputplan.KeyCode `json:"key"`
	Macro macrolibrary.ID   `json:"macro"`
}

// Decode returns the complete keyboard state: every key absent from the
// document keeps its factory action.
func Decode(reader io.Reader) (engine.Keys, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxBytes+1))
	if err != nil {
		return engine.Keys{}, fmt.Errorf("read key configuration: %w", err)
	}
	if len(data) > MaxBytes {
		return engine.Keys{}, errors.New("key configuration too large")
	}
	var doc struct {
		Format string                `json:"format"`
		Keys   map[keyz.KeyID]target `json:"keys"`
		Macros []json.RawMessage     `json:"macros"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return engine.Keys{}, fmt.Errorf("decode key configuration: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return engine.Keys{}, errors.New("unexpected data after the key configuration")
	}
	if doc.Format != Format {
		return engine.Keys{}, errors.New("unsupported key configuration format")
	}
	keys := engine.FactoryKeys()
	play, block, err := compile(doc.Macros)
	if err != nil {
		return engine.Keys{}, err
	}
	keys.Macros = block
	for id, wanted := range doc.Keys {
		action, err := wanted.action(play)
		if err != nil {
			return engine.Keys{}, fmt.Errorf("key %q: %w", id, err)
		}
		if err := keys.Base.Assign(id, action); err != nil {
			return engine.Keys{}, err
		}
	}
	return keys, nil
}

func (t target) action(play map[macrolibrary.ID]keyz.Action) (keyz.Action, error) {
	if (t.Key == 0) == (t.Macro == "") {
		return keyz.Action{}, errors.New("exactly one of key or macro is required")
	}
	if t.Macro != "" {
		action, known := play[t.Macro]
		if !known {
			return keyz.Action{}, fmt.Errorf("unknown macro %q", t.Macro)
		}
		return action, nil
	}
	usage, err := usageOf(t.Key)
	return keyz.KeyAction(usage), err
}

func compile(documents []json.RawMessage) (map[macrolibrary.ID]keyz.Action, keyz.MacroBlock, error) {
	play := make(map[macrolibrary.ID]keyz.Action, len(documents))
	macros := make([][]keyz.MacroStep, 0, len(documents))
	for index, document := range documents {
		macro, err := macrolibrary.Decode(bytes.NewReader(document))
		if err != nil {
			return nil, keyz.MacroBlock{}, fmt.Errorf("macro %d: %w", index+1, err)
		}
		if _, duplicate := play[macro.ID]; duplicate {
			return nil, keyz.MacroBlock{}, fmt.Errorf("duplicate macro %q", macro.ID)
		}
		action, err := keyz.MacroAction(index, macro.Cycles)
		if err != nil {
			return nil, keyz.MacroBlock{}, err
		}
		steps, err := stepsOf(macro.Events)
		if err != nil {
			return nil, keyz.MacroBlock{}, fmt.Errorf("macro %q: %w", macro.ID, err)
		}
		play[macro.ID] = action
		macros = append(macros, steps)
	}
	block, err := keyz.EncodeMacros(macros)
	return play, block, err
}

// stepsOf moves each delay from before a transition to after the previous one,
// as the keyboard expects. The first delay therefore separates cycles.
func stepsOf(events []inputplan.MacroEvent) ([]keyz.MacroStep, error) {
	steps := make([]keyz.MacroStep, len(events))
	for i, event := range events {
		usage, err := usageOf(event.Code)
		if err != nil {
			return nil, err
		}
		steps[i] = keyz.MacroStep{
			Usage:   usage,
			Release: event.Action == inputplan.Release,
			Delay:   uint32(events[(i+1)%len(events)].Delay),
		}
	}
	return steps, nil
}

// Choice is one key of the diagram: Code can be the target of an assignment,
// and Assignable tells whether the key itself can receive one.
type Choice struct {
	ID         keyz.KeyID        `json:"id"`
	Code       inputplan.KeyCode `json:"code"`
	Assignable bool              `json:"assignable"`
}

// Choices lists every diagram key which has an ordinary factory action.
func Choices() []Choice {
	codes := make(map[keyz.Usage]inputplan.KeyCode, len(usages))
	for code, usage := range usages {
		codes[usage] = inputplan.KeyCode(code)
	}
	var choices []Choice
	for id, usage := range keyz.DiagramUsages() {
		choices = append(choices, Choice{ID: id, Code: codes[usage], Assignable: keyz.Assignable(id)})
	}
	return choices
}

func usageOf(code inputplan.KeyCode) (keyz.Usage, error) {
	if int(code) >= len(usages) || usages[code] == 0 {
		return 0, fmt.Errorf("unsupported key code %d", code)
	}
	return usages[code], nil
}

// usages converts Linux EV_KEY codes to HID usages.
var usages = [...]keyz.Usage{
	1: 0x29, 0x1e, 0x1f, 0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x2d, 0x2e, 0x2a, // Esc to Backspace
	15: 0x2b, 0x14, 0x1a, 0x08, 0x15, 0x17, 0x1c, 0x18, 0x0c, 0x12, 0x13, 0x2f, 0x30, 0x28, // Tab to Enter
	29: 0xe0, 0x04, 0x16, 0x07, 0x09, 0x0a, 0x0b, 0x0d, 0x0e, 0x0f, 0x33, 0x34, 0x35, // left Ctrl to grave
	42: 0xe1, 0x31, 0x1d, 0x1b, 0x06, 0x19, 0x05, 0x11, 0x10, 0x36, 0x37, 0x38, 0xe5, // left to right Shift
	55: 0x55, 0xe2, 0x2c, 0x39, // keypad *, left Alt, Space, Caps Lock
	59: 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40, 0x41, 0x42, 0x43, // F1 to F10
	69: 0x53, 0x47, 0x5f, 0x60, 0x61, 0x56, 0x5c, 0x5d, 0x5e, 0x57, 0x59, 0x5a, 0x5b, 0x62, 0x63, // Num Lock, Scroll Lock, keypad
	86: 0x64, 0x44, 0x45, // ISO key, F11, F12
	96: 0x58, 0xe4, 0x54, // keypad Enter, right Ctrl, keypad /
	100: 0xe6,                                                       // right Alt
	102: 0x4a, 0x52, 0x4b, 0x50, 0x4f, 0x4d, 0x51, 0x4e, 0x49, 0x4c, // Home to Delete
	125: 0xe3, 0xe7, 0x65, // Meta keys, Compose
}
