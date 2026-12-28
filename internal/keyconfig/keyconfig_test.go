package keyconfig

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
)

func TestDecodeHardwareTrialExample(t *testing.T) {
	file, err := os.Open("../../docs/examples/keys-trial.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	keys, err := Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	want := engine.FactoryKeys()
	for id, action := range map[keyz.KeyID]keyz.Action{
		"k-caps": {0, 0, 0, 0x3e}, "k-f8": {3, 1, 1, 0}, "k-f9": {3, 1, 3, 1},
	} {
		if err := want.Base.Assign(id, action); err != nil {
			t.Fatal(err)
		}
	}
	if keys.Base != want.Base {
		t.Fatal("unexpected key layer")
	}
	// The second macro: Shift down, B down, B up, Shift up, then the pause.
	const second = "024d00" + "100014e1" + "00001405" + "80001405" + "90012ce1"
	if !strings.Contains(hex.EncodeToString(keys.Macros[:]), second) {
		t.Fatalf("macros % x", keys.Macros)
	}
}

func TestDecodeRejectsInvalidDocuments(t *testing.T) {
	const macro = `{"format":"keyz-macro-v1","id":"m","name":"M","cycles":1,"events":[{"code":30,"action":1,"delay_ms":0},{"code":30,"action":0,"delay_ms":5}]}`
	document := func(keys, macros string) string {
		return `{"format":"keyz-keys-v1","keys":{` + keys + `},"macros":[` + macros + `]}`
	}
	if _, err := Decode(strings.NewReader(document(`"k-a":{"macro":"m"}`, macro))); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{
		"format":          `{"format":"other"}`,
		"unknown field":   `{"format":"keyz-keys-v1","extra":1}`,
		"trailing data":   document("", "") + "{}",
		"missing target":  document(`"k-a":{}`, ""),
		"two targets":     document(`"k-a":{"key":30,"macro":"m"}`, macro),
		"unknown macro":   document(`"k-a":{"macro":"x"}`, macro),
		"duplicate macro": document("", macro+","+macro),
		"unknown code":    document(`"k-a":{"key":84}`, ""),
		"huge code":       document(`"k-a":{"key":60000}`, ""),
		"unreadable key":  document(`"k-enter":{"key":30}`, ""),
		"Fn":              document(`"k-fn":{"key":30}`, ""),
		"too large":       strings.Repeat(" ", MaxBytes+1),
	} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestChoicesCoverTheDiagramExceptFn(t *testing.T) {
	assignable := 0
	for _, choice := range Choices() {
		if choice.Code == 0 || choice.ID == "k-fn" {
			t.Fatalf("unusable choice %+v", choice)
		}
		if choice.Assignable {
			assignable++
		}
	}
	if len(Choices()) != 97 || assignable != 58 {
		t.Fatalf("%d choices, %d assignable", len(Choices()), assignable)
	}
}

func TestEverySupportedMacroCodeHasOneUsage(t *testing.T) {
	seen := map[keyz.Usage]int{}
	for code, usage := range usages {
		if usage == 0 {
			continue
		}
		if other, duplicate := seen[usage]; duplicate {
			t.Fatalf("codes %d and %d share usage %#x", other, code, usage)
		}
		seen[usage] = code
	}
	for code, want := range map[int]keyz.Usage{14: 0x2a, 28: 0x28, 41: 0x35, 54: 0xe5, 57: 0x2c, 58: 0x39, 68: 0x43, 83: 0x63, 88: 0x45, 98: 0x54, 111: 0x4c, 127: 0x65} {
		if usages[code] != want {
			t.Fatalf("code %d: %#x, want %#x", code, usages[code], want)
		}
	}
	if len(seen) != 103 {
		t.Fatalf("%d usages", len(seen))
	}
}
