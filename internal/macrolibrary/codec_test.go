package macrolibrary

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"keyz-elite-400/internal/inputplan"
)

func TestPortableMacroRoundTrip(t *testing.T) {
	want := Macro{ID: "test-key", Name: "Démo clavier", Cycles: 2, Events: []inputplan.MacroEvent{
		{Code: inputplan.KeyF5, Action: inputplan.Press},
		{Code: inputplan.KeyF5, Action: inputplan.Release, Delay: 20},
	}}
	var encoded bytes.Buffer
	if err := Encode(&encoded, want); err != nil {
		t.Fatal(err)
	}
	if got, err := Decode(bytes.NewReader(encoded.Bytes())); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip: %#v, %v", got, err)
	}
	var again bytes.Buffer
	if err := Encode(&again, want); err != nil || !bytes.Equal(again.Bytes(), encoded.Bytes()) {
		t.Fatalf("serialization was not stable: %v", err)
	}
}

func TestMacroImportRefusesInvalidDocuments(t *testing.T) {
	const valid = `{"format":"keyz-macro-v1","id":"test-key","name":"Demo","cycles":2,"events":[{"code":63,"action":1,"delay_ms":0},{"code":63,"action":0,"delay_ms":20}]}`
	for name, document := range map[string]string{
		"unknown field":       strings.Replace(valid, `"cycles":2`, `"cycles":2,"extra":true`, 1),
		"trailing object":     valid + "{}",
		"other version":       strings.Replace(valid, Format, "keyz-macro-v2", 1),
		"release omitted":     strings.Replace(valid, `"action":0,`, "", 1),
		"delay omitted":       strings.Replace(valid, `,"delay_ms":0`, "", 1),
		"unbalanced sequence": strings.Replace(valid, `"action":0`, `"action":1`, 1),
		"invalid cycles":      strings.Replace(valid, `"cycles":2`, `"cycles":4`, 1),
		"oversized":           valid + strings.Repeat(" ", MaxDocumentBytes),
		"invalid ID":          strings.Replace(valid, `"test-key"`, `"../test-key"`, 1),
		"control in name":     strings.Replace(valid, `"Demo"`, `"Demo\n"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(document)); err == nil {
				t.Fatal("accepted invalid macro document")
			}
		})
	}
}
