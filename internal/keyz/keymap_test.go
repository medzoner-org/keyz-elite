package keyz

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"
)

func TestFactoryKeymapMatchesTableRestoredOnHardware(t *testing.T) {
	layer := FactoryKeymap()
	sum := sha256.Sum256(layer[:])
	if got := hex.EncodeToString(sum[:]); got != "e2eeb574fe1803bc20cddb0cc2edc4192ae006c9fcd9416c98514f5c5dfd37ef" {
		t.Fatalf("factory layer hash %s", got)
	}
	if changed := layer.Prefix().Changed(); len(changed) != 0 {
		t.Fatalf("factory keys reported as changed: %v", changed)
	}
	report := layer.Report()
	if hex.EncodeToString(report[:8]) != "0903000001000002" || Keymap(report[8:]) != layer {
		t.Fatal("unexpected key write")
	}
}

func TestAssignOnlyAcceptsVerifiableKeys(t *testing.T) {
	layer := FactoryKeymap()
	if err := layer.Assign("k-caps", KeyAction(0x3e)); err != nil {
		t.Fatal(err)
	}
	if err := layer.Assign("k-a", KeyAction(0xe6)); err != nil {
		t.Fatal(err)
	}
	if got := Action(layer[12:16]); got != (Action{3: 0x3e}) {
		t.Fatalf("Caps Lock action % x", got)
	}
	changed := layer.Prefix().Changed()
	slices.Sort(changed)
	if !slices.Equal(changed, []KeyID{"k-a", "k-caps"}) {
		t.Fatalf("changed %v", changed)
	}
	if FactoryKeymap().WithPrefix(layer.Prefix()) != layer {
		t.Fatal("prefix not preserved")
	}
	for id, slot := range keyLEDs {
		refused := slot >= ReadableKeys || id == "k-fn"
		candidate := FactoryKeymap()
		if err := candidate.Assign(id, KeyAction(4)); (err != nil) != refused {
			t.Fatalf("%s in slot %d: %v", id, slot, err)
		}
	}
	if err := layer.Assign("k-unknown", KeyAction(4)); err == nil {
		t.Fatal("unknown key accepted")
	}
}

func TestEncodeMacrosMatchesHardwareTrialLayout(t *testing.T) {
	block, err := EncodeMacros([][]MacroStep{
		{{Usage: 5, Delay: 50}, {Usage: 5, Release: true}},
		{{Usage: 0xe1, Delay: 0x12345}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const want = "08000b0013000700" + "024d00" + "00003205" + "80000005" + "024d00" + "112345e1"
	if got := hex.EncodeToString(block[:len(want)/2]); got != want {
		t.Fatalf("macros %s", got)
	}
	report := block.Report()
	if hex.EncodeToString(report[:8]) != "090500000100fc00" || MacroBlock(report[8:260]) != block {
		t.Fatal("unexpected macro write")
	}
	if empty, err := EncodeMacros(nil); err != nil || empty != (MacroBlock{}) {
		t.Fatalf("no macro: %v", err)
	}
	full := slices.Repeat([]MacroStep{{Usage: 5}}, 61) // 4 + 3 + 61*4 = 251 bytes.
	if _, err := EncodeMacros([][]MacroStep{full}); err != nil {
		t.Fatal(err)
	}
	for _, steps := range [][]MacroStep{append(full, MacroStep{Usage: 5}), {{Delay: 1}}, {{Usage: 5, Delay: maxMacroDelay + 1}}} {
		if _, err := EncodeMacros([][]MacroStep{steps}); err == nil {
			t.Fatalf("accepted %d steps", len(steps))
		}
	}
}

func TestParseKeysRejectsUnexpectedReplies(t *testing.T) {
	query := KeymapQuery().Report()
	valid := query[:8+readableSize]
	if _, err := ParseKeymap(valid); err != nil {
		t.Fatal(err)
	}
	for _, reply := range [][]byte{nil, valid[:len(valid)-1], query[:]} {
		if _, err := ParseKeymap(reply); err == nil {
			t.Fatalf("accepted %d bytes", len(reply))
		}
	}
	if _, err := ParseMacros(valid); err == nil {
		t.Fatal("key reply accepted as macros")
	}
}

// LED indices come from the OEM layout, usages from the HID keyboard page.
func TestNavigationAndKeypadIDsMatchTheirKeys(t *testing.T) {
	want := map[KeyID]struct {
		led   byte
		usage Usage
	}{
		"k-delete": {78, 0x4c}, "k-insert": {90, 0x49}, "k-end": {96, 0x4d},
		"k-right": {95, 0x4f}, "k-left": {83, 0x50}, "k-down": {89, 0x51}, "k-up": {88, 0x52},
		"k-numlock": {91, 0x53}, "k-kp-slash": {97, 0x54}, "k-kp-asterisk": {103, 0x55},
		"k-kp-minus": {109, 0x56}, "k-kp-plus": {110, 0x57}, "k-kp-enter": {112, 0x58},
		"k-kp-1": {94, 0x59}, "k-kp-2": {100, 0x5a}, "k-kp-3": {106, 0x5b},
		"k-kp-4": {93, 0x5c}, "k-kp-5": {99, 0x5d}, "k-kp-6": {105, 0x5e},
		"k-kp-7": {92, 0x5f}, "k-kp-8": {98, 0x60}, "k-kp-9": {104, 0x61},
		"k-kp-0": {101, 0x62}, "k-kp-dot": {107, 0x63},
	}
	found := 0
	for id, usage := range DiagramUsages() {
		key, checked := want[id]
		if !checked {
			continue
		}
		found++
		if keyLEDs[id] != key.led || usage != key.usage || Assignable(id) {
			t.Errorf("%s: LED %d, usage %#x, assignable %t", id, keyLEDs[id], usage, Assignable(id))
		}
	}
	if found != len(want) {
		t.Fatalf("%d of %d keys found", found, len(want))
	}
}

func TestIsKeysWrite(t *testing.T) {
	layer := FactoryKeymap()
	if err := layer.Assign("k-caps", KeyAction(0x3e)); err != nil {
		t.Fatal(err)
	}
	macros := MacroBlock{0: 4, 251: 1}
	for name, report := range map[string]Report{"keys": layer.Report(), "macros": macros.Report(), "no macro": MacroBlock{}.Report()} {
		if !IsKeysWrite(report) {
			t.Errorf("%s refused", name)
		}
	}
	altered := func(report Report, offset int, value byte) Report {
		report[offset] = value
		return report
	}
	for name, report := range map[string]Report{
		"empty":           {},
		"key query":       KeymapQuery().Report(),
		"macro query":     MacroQuery().Report(),
		"other command":   altered(layer.Report(), 1, 0x07),
		"other layer":     altered(layer.Report(), 4, 2),
		"unreadable slot": altered(layer.Report(), len(keymapWriteHeader)+readableSize, 1),
		"no marker":       altered(layer.Report(), 519, 0),
		"extra data":      altered(macros.Report(), len(macroWriteHeader)+readableSize, 1),
	} {
		if IsKeysWrite(report) {
			t.Errorf("%s accepted", name)
		}
	}
}
