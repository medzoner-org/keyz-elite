package macrolibrary

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const collectionMacro = `{"format":"keyz-macro-v1","id":"test-key","name":"Demo","cycles":1,"events":[{"code":63,"action":1,"delay_ms":0},{"code":63,"action":0,"delay_ms":20}]}`

func TestCollectionRoundTrip(t *testing.T) {
	macro, err := Decode(strings.NewReader(collectionMacro))
	if err != nil {
		t.Fatal(err)
	}
	want := make([]Macro, MaxMacros)
	for i := range want {
		want[i] = macro
		want[i].ID = ID(fmt.Sprintf("test-%d", i))
	}
	for _, macros := range [][]Macro{want[:0], want} {
		var out bytes.Buffer
		if err := EncodeCollection(&out, macros); err != nil {
			t.Fatal(err)
		}
		got, err := DecodeCollection(&out)
		if err != nil || !reflect.DeepEqual(got, macros) {
			t.Fatalf("collection round trip: got %d macros, want %d, err = %v", len(got), len(macros), err)
		}
	}
}

func TestDecodeCollectionRefusesInvalidSnapshot(t *testing.T) {
	const prefix = `{"format":"keyz-macro-collection-v1","macros":[`
	valid := prefix + collectionMacro + `]}`
	badChild := strings.Replace(collectionMacro, `,"action":0`, "", 1)
	for name, text := range map[string]string{
		"unknown field":    strings.Replace(valid, `"macros"`, `"extra":0,"macros"`, 1),
		"trailing input":   valid + ` null`,
		"wrong version":    strings.Replace(valid, CollectionFormat, "other-v1", 1),
		"missing macros":   `{"format":"keyz-macro-collection-v1"}`,
		"null macros":      `{"format":"keyz-macro-collection-v1","macros":null}`,
		"duplicate field":  prefix + badChild + `],"macros":[]}`,
		"case alias":       prefix + badChild + `],"Macros":[]}`,
		"duplicate format": `{"format":"other-v1","format":"keyz-macro-collection-v1","macros":[]}`,
		"duplicate ID":     prefix + collectionMacro + "," + collectionMacro + `]}`,
		"invalid second":   prefix + collectionMacro + "," + badChild + `]}`,
		"too many":         prefix + strings.Repeat(collectionMacro+",", MaxMacros) + collectionMacro + `]}`,
		"oversized child":  prefix + strings.Replace(collectionMacro, `"id"`, strings.Repeat(" ", MaxDocumentBytes)+`"id"`, 1) + `]}`,
		"oversized total":  valid + strings.Repeat(" ", maxCollection),
		"invalid UTF-8":    strings.Replace(valid, "Demo", "\xff", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if macros, err := DecodeCollection(strings.NewReader(text)); err == nil || macros != nil {
				t.Fatal("invalid snapshot was not rejected atomically")
			}
		})
	}
}

func TestEncodeCollectionRejectsBeforeWriting(t *testing.T) {
	macro, err := Decode(strings.NewReader(collectionMacro))
	if err != nil {
		t.Fatal(err)
	}
	for _, macros := range [][]Macro{{macro, macro}, {macro, {}}, make([]Macro, MaxMacros+1)} {
		var out bytes.Buffer
		if err := EncodeCollection(&out, macros); err == nil || out.Len() != 0 {
			t.Fatal("invalid snapshot was not rejected before writing")
		}
	}
}
