package keyz

import (
	"encoding/json"
	"testing"
)

func TestDrawingReportPlacesPlanesOnKnownLEDsOnly(t *testing.T) {
	background := Color{1, 2, 3}
	report, err := Drawing{Background: background, Keys: map[KeyID]Color{"k-caps": {0xff, 0x80, 0x40}}}.Report()
	if err != nil {
		t.Fatal(err)
	}
	if string(report[:8]) != perKeyHeader {
		t.Fatalf("header: % x", report[:8])
	}
	known := map[byte]bool{}
	for _, led := range keyLEDs {
		known[led] = true
	}
	if len(known) != 98 || len(keyLEDs) != 98 {
		t.Fatalf("LED table: %d distinct", len(known))
	}
	for led := range byte(perKeyPlaneSize) {
		want := Color{}
		if known[led] {
			want = background
		}
		if led == 3 {
			want = Color{0xff, 0x80, 0x40}
		}
		at := 8 + int(led)
		if got := (Color{report[at], report[at+126], report[at+252]}); got != want {
			t.Fatalf("LED %d: %v, want %v", led, got, want)
		}
	}
	for _, value := range report[8+378:] {
		if value != 0 {
			t.Fatal("data after the three planes")
		}
	}
	if _, err := (Drawing{Keys: map[KeyID]Color{"k-menu": {}}}).Report(); err == nil {
		t.Fatal("unknown key accepted")
	}
}

func TestDrawingJSONRejectsMalformedColors(t *testing.T) {
	var drawing Drawing
	if err := json.Unmarshal([]byte(`{"background":"#0000FF","keys":{"k-a":"#ff8000"}}`), &drawing); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(drawing)
	if err != nil || string(raw) != `{"background":"#0000ff","keys":{"k-a":"#ff8000"}}` {
		t.Fatalf("round trip: %s, %v", raw, err)
	}
	for _, value := range []string{"", "red", "#fff", "#gggggg", "0000ff0", "#0000ff0"} {
		if err := new(Color).UnmarshalText([]byte(value)); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}

func TestSelfDefineRoundTripsWithOrdinaryEffects(t *testing.T) {
	baseline := baselineProfile()
	baseline[0x5e], baseline[bankOffset] = 20, bankZero
	custom, err := baseline.WithSelfDefine()
	if err != nil {
		t.Fatal(err)
	}
	status, err := custom.Status()
	if err != nil || status != (Status{Effect: SelfDefine, Name: "self-define", Brightness: 100}) {
		t.Fatalf("status %+v, %v", status, err)
	}
	for _, pair := range [][2]Profile{{baseline, custom}, {custom, baseline}} {
		if err := pair[0].CanRestoreFrom(pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	foreign := custom
	foreign[3]++
	if err := baseline.CanRestoreFrom(foreign); err == nil {
		t.Fatal("unrelated change accepted")
	}
	static, err := mustEffect(t, "static").Apply(custom)
	if err != nil || static[customOffset] != 0 || static[modeOffset] != 1 {
		t.Fatalf("leaving per-key colors: %v", err)
	}
	for offset, value := range map[int]byte{customOffset: 0, bankOffset: 0x21, modeOffset: 21} {
		if _, err := mutate(custom, offset, value).Status(); err == nil {
			t.Fatalf("accepted unknown custom layout at %#x", offset)
		}
	}
}

func TestIsDrawingWrite(t *testing.T) {
	write, err := Drawing{Background: Color{1, 2, 3}, Keys: map[KeyID]Color{"k-caps": {0xff, 0x80, 0x40}}}.Report()
	if err != nil {
		t.Fatal(err)
	}
	if !IsDrawingWrite(write) {
		t.Error("drawing refused")
	}
	altered := func(offset int, value byte) Report {
		report := write
		report[offset] = value
		return report
	}
	for name, report := range map[string]Report{
		"empty":         {},
		"profile query": ProfileQuery().Report(),
		"keys":          FactoryKeymap().Report(),
		"other command": altered(1, 5),
		"other bank":    altered(4, 2),
		"unknown LED":   altered(len(perKeyHeader)+76, 1),
		"extra data":    altered(len(perKeyHeader)+3*perKeyPlaneSize, 1),
	} {
		if IsDrawingWrite(report) {
			t.Errorf("%s accepted", name)
		}
	}
}
