// Package inputplan validates synthetic keyboard changes and builds in-memory
// previews. It has no device, clock, executor or persistence dependencies.
package inputplan

import (
	"errors"
	"fmt"
	"strings"
)

// KeyCode is a Linux EV_KEY code, independent of any layout or legend.
type KeyCode uint16

const (
	KeyCapsLock KeyCode = 58
	KeyF5       KeyCode = 63
)

// supported reports whether code is in the preview's ordinary keyboard subset.
// The ranges cover the main keyboard and numpad, ISO/F11/F12, keypad
// Enter/right Ctrl/keypad divide, right Alt, navigation, and Meta/Compose.
// Multimedia, system keys such as SysRq, and pointer buttons are excluded.
func (code KeyCode) supported() bool {
	return (code >= 1 && code <= 83) ||
		(code >= 86 && code <= 88) ||
		(code >= 96 && code <= 98) ||
		code == 100 ||
		(code >= 102 && code <= 111) ||
		(code >= 125 && code <= 127)
}

// ScanCode is a Linux source scancode, not a Linux key code or a USB slot.
type ScanCode uint32

// InterfaceID identifies one interface in a synthetic keyboard fixture.
type InterfaceID string

// InterfaceSnapshot contains only scancodes known to be remappable on this
// synthetic interface, with their current codes.
type InterfaceSnapshot struct {
	ID       InterfaceID
	Mappings map[ScanCode]KeyCode
}

// RemapChange describes one mapping, including the value to restore.
type RemapChange struct {
	Interface InterfaceID `json:"interface"`
	Before    KeyCode     `json:"before"`
	After     KeyCode     `json:"after"`
}

// RemapPlan describes the same source scancode on both synthetic interfaces.
type RemapPlan struct {
	ScanCode ScanCode       `json:"scan_code"`
	Changes  [2]RemapChange `json:"changes"`
}

// DemoRemap is shared by the CLI and desktop; its snapshots are fictional.
func DemoRemap(reverse bool) (RemapPlan, error) {
	const capsLock = ScanCode(0x70039)
	plan, err := PlanRemap([]InterfaceSnapshot{
		{ID: "simulation-1", Mappings: map[ScanCode]KeyCode{capsLock: KeyCapsLock}},
		{ID: "simulation-2", Mappings: map[ScanCode]KeyCode{capsLock: KeyCapsLock}},
	}, capsLock, KeyF5)
	if err != nil {
		return RemapPlan{}, err
	}
	if reverse {
		return plan.Reverse(), nil
	}
	return plan, nil
}

// Reverse returns the inverse description without changing the original plan.
func (p RemapPlan) Reverse() RemapPlan {
	for i := range p.Changes {
		change := &p.Changes[i]
		change.Before, change.After = change.After, change.Before
	}
	return p
}

// PlanRemap plans a single scancode-to-code change for exactly two interfaces
// of the same synthetic keyboard. It preserves their input order and returns
// no partial plan on error.
func PlanRemap(interfaces []InterfaceSnapshot, scan ScanCode, target KeyCode) (RemapPlan, error) {
	var plan RemapPlan
	if len(interfaces) != len(plan.Changes) {
		return RemapPlan{}, errors.New("remapping requires exactly two synthetic interfaces")
	}
	if interfaces[0].ID == interfaces[1].ID {
		return RemapPlan{}, errors.New("ambiguous interface identities")
	}
	if !target.supported() {
		return RemapPlan{}, errors.New("unsupported target code")
	}

	plan.ScanCode = scan
	for i, snapshot := range interfaces {
		id := string(snapshot.ID)
		if id == "" || strings.TrimSpace(id) != id {
			return RemapPlan{}, fmt.Errorf("interface %d: empty or untrimmed identifier", i+1)
		}
		before, ok := snapshot.Mappings[scan]
		if !ok || !before.supported() {
			return RemapPlan{}, fmt.Errorf("interface %d: unsupported original mapping", i+1)
		}
		plan.Changes[i] = RemapChange{Interface: snapshot.ID, Before: before, After: target}
	}
	return plan, nil
}
