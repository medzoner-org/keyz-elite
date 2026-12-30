package keyz

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestParityVectors(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/hid-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		IdentityReply string   `json:"identity_reply"`
		ProfileHeader string   `json:"profile_header"`
		ProfileRows   []string `json:"profile_rows"`
		WriteHeader   string   `json:"write_header"`
		StaticChange  [2]byte  `json:"static_change"`
		DimChange     [2]byte  `json:"dim_change"`
	}
	if err := json.Unmarshal(raw, &vector); err != nil {
		t.Fatal(err)
	}
	decode := func(s string) []byte {
		t.Helper()
		result, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	id := decode(vector.IdentityReply)
	if err := ParseIdentity(id); err != nil {
		t.Fatal(err)
	}
	idRequest := IdentityQuery().Report()
	if !bytes.Equal(idRequest[:8], id[:8]) ||
		!bytes.Equal(idRequest[8:], make([]byte, len(idRequest)-8)) {
		t.Fatal("incorrect identity request")
	}
	reply := append(decode(vector.ProfileHeader), decode(strings.Join(vector.ProfileRows, ""))...)
	profile, err := ParseProfile(reply)
	if err != nil {
		t.Fatal(err)
	}
	status, err := profile.Status()
	if err != nil || status != (Status{11, "neon-stream", 100}) {
		t.Fatalf("status = %+v, %v", status, err)
	}
	query := ProfileQuery().Report()
	if !bytes.Equal(query[:], append(decode(vector.ProfileHeader), make([]byte, len(query)-8)...)) {
		t.Fatal("incorrect profile request")
	}
	for _, diff := range [][2]byte{vector.StaticChange, vector.DimChange} {
		target := profile
		target[diff[0]] = diff[1]
		if err := profile.CanRestoreFrom(target); err != nil {
			t.Fatal(err)
		}
		report, err := WriteReport(target)
		want := append(decode(vector.WriteHeader), target[:]...)
		want = append(want, make([]byte, len(report)-len(want))...)
		if err != nil || !bytes.Equal(report[:], want) {
			t.Fatalf("incorrect write report for offset %d: %v", diff[0], err)
		}
	}
	target := profile
	target[vector.StaticChange[0]] = vector.StaticChange[1]
	target[vector.DimChange[0]] = vector.DimChange[1]
	if err := profile.CanRestoreFrom(target); err != nil {
		t.Fatalf("effect and brightness changed together: %v", err)
	}
}

func TestRestoreEffectAndBrightness(t *testing.T) {
	baseline := Profile{modeOffset: 1, 0x38: 0xff, 0x39: 0xff, 126: 0x5a, 127: 0xa5}
	for effect := range effects {
		if effect > 0 {
			baseline[brightnessOffset(EffectID(effect))] = 20
		}
	}
	rainbow := baseline
	rainbow[modeOffset] = 3
	rainbow[brightnessOffset(3)] = 8
	dimmedFirst := rainbow
	dimmedFirst[brightnessOffset(1)] = 4
	for _, current := range []Profile{rainbow, dimmedFirst} {
		if err := baseline.CanRestoreFrom(current); err != nil {
			t.Fatal(err)
		}
	}
	for name, change := range map[string][2]byte{
		"another effect":  {byte(brightnessOffset(2)), 8},
		"previous tier":   {byte(brightnessOffset(1)), 3},
		"animation":       {byte(brightnessOffset(3)) + 1, 0x50},
		"debounce":        {debounceOffset, 2},
		"unknown setting": {3, 1},
	} {
		current := rainbow
		current[change[0]] = change[1]
		if baseline.CanRestoreFrom(current) == nil {
			t.Errorf("accepted another change: %s", name)
		}
	}
	damaged := baseline
	damaged[brightnessOffset(3)] = 3
	if damaged.CanRestoreFrom(rainbow) == nil {
		t.Error("accepted a backup with an unknown brightness tier")
	}
}

func TestInvalidResponses(t *testing.T) {
	for _, id := range [][]byte{[]byte(identityReply[:13]), []byte(identityHeader), make([]byte, 521)} {
		if ParseIdentity(id) == nil {
			t.Fatal("accepted invalid identity")
		}
	}
	valid := append([]byte(profileHeader), make([]byte, len(Profile{}))...)
	copy(valid[len(valid)-2:], "\x5a\xa5")
	wrongHeader := bytes.Clone(valid)
	wrongHeader[1] = 4
	wrongMarker := bytes.Clone(valid)
	wrongMarker[len(wrongMarker)-1] = 0
	for name, reply := range map[string][]byte{
		"short": valid[:len(valid)-1], "header": wrongHeader, "marker": wrongMarker,
		"long": append(valid, make([]byte, 521-len(valid))...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseProfile(reply); err == nil {
				t.Fatal("accepted invalid profile")
			}
		})
	}
	padded := append(valid, make([]byte, 520-len(valid))...)
	if _, err := ParseProfile(padded); err != nil {
		t.Fatalf("valid padded response: %v", err)
	}
}

func TestStatusRejectsUnknownLayoutEffectAndBrightness(t *testing.T) {
	baseline := Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
	for _, invalid := range [][2]byte{{9, 1}, {10, 6}, {10, 255}, {0x38, 0}, {78, 3}, {78, 24}} {
		p := baseline
		p[invalid[0]] = invalid[1]
		if _, err := p.Status(); err == nil {
			t.Fatalf("accepted invalid field at %d with value %d", invalid[0], invalid[1])
		}
	}
}

func TestIsProfileWrite(t *testing.T) {
	profile := Profile{modeOffset: 1, 0x38: 0xff, 0x39: 0xff, 0x3a: 20, 126: 0x5a, 127: 0xa5}
	write, err := WriteReport(profile)
	if err != nil {
		t.Fatal(err)
	}
	if !IsProfileWrite(write) {
		t.Error("profile write refused")
	}
	custom, err := profile.WithSelfDefine()
	if err != nil {
		t.Fatal(err)
	}
	if write, err := WriteReport(custom); err != nil || !IsProfileWrite(write) {
		t.Errorf("per-key mode refused: %v", err)
	}
	altered := func(offset int, value byte) Report {
		report := write
		report[offset] = value
		return report
	}
	for name, report := range map[string]Report{
		"empty":          {},
		"profile query":  ProfileQuery().Report(),
		"keymap query":   KeymapQuery().Report(),
		"other command":  altered(1, 0x05),
		"other bank":     altered(4, 2),
		"unknown effect": altered(len(writeHeader)+modeOffset, 19),
		"no marker":      altered(len(writeHeader)+126, 0),
		"extra data":     altered(519, 1),
	} {
		if IsProfileWrite(report) {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestIsQuery(t *testing.T) {
	for _, query := range []Query{IdentityQuery(), ProfileQuery(), KeymapQuery(), MacroQuery()} {
		report := query.Report()
		if !IsQuery(report) {
			t.Errorf("query % x refused", report[:8])
		}
		report[len(report)-1] = 1
		if IsQuery(report) {
			t.Errorf("altered query % x accepted", report[:8])
		}
	}
	drawing, err := Drawing{}.Report()
	if err != nil {
		t.Fatal(err)
	}
	for name, report := range map[string]Report{
		"empty": {}, "keys": FactoryKeymap().Report(), "macros": MacroBlock{}.Report(), "colors": drawing,
	} {
		if IsQuery(report) {
			t.Errorf("%s accepted", name)
		}
	}
}
