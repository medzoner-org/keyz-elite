package keyz

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type parityVector struct {
	ProfileHeader string   `json:"profile_header"`
	ProfileRows   []string `json:"profile_rows"`
	StaticChange  [2]byte  `json:"static_change"`
	DimChange     [2]byte  `json:"dim_change"`
	profile       Profile
}

// fixtureProfile loads the shared synthetic vector of testdata/hid-v1.json,
// which the former Python reference client also passed.
func fixtureProfile(t *testing.T) parityVector {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/hid-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector parityVector
	if err := json.Unmarshal(raw, &vector); err != nil {
		t.Fatal(err)
	}
	header, err := hex.DecodeString(vector.ProfileHeader)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := hex.DecodeString(strings.Join(vector.ProfileRows, ""))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ParseProfile(append(header, rows...))
	if err != nil {
		t.Fatal(err)
	}
	vector.profile = profile
	return vector
}

// baselineProfile is a synthetic default lighting profile.
func baselineProfile() Profile {
	var profile Profile
	profile[modeOffset] = 11
	profile[0x38], profile[0x39] = 0xff, 0xff
	profile[brightnessOffset(11)] = 20
	profile[126], profile[127] = 0x5a, 0xa5
	return profile
}

func differingBytes(before, after Profile) []int {
	var offsets []int
	for index := range before {
		if before[index] != after[index] {
			offsets = append(offsets, index)
		}
	}
	return offsets
}

func mutate(profile Profile, offset int, value byte) Profile {
	profile[offset] = value
	return profile
}

func mustBrightness(t *testing.T, level Brightness) Change {
	t.Helper()
	change, err := BrightnessChange(level)
	if err != nil {
		t.Fatal(err)
	}
	return change
}

func mustEffect(t *testing.T, name string) Change {
	t.Helper()
	change, err := EffectChange(name)
	if err != nil {
		t.Fatal(err)
	}
	return change
}

func TestChangeMatchesReferenceVectors(t *testing.T) {
	t.Parallel()
	vector := fixtureProfile(t)
	baseline := vector.profile

	t.Run("static", func(t *testing.T) {
		fromEffect, err := mustEffect(t, "static").Apply(baseline)
		if err != nil {
			t.Fatal(err)
		}
		want := mutate(baseline, int(vector.StaticChange[0]), vector.StaticChange[1])
		if fromEffect != want {
			t.Fatalf("static change = %v, want offset %d value %d",
				differingBytes(baseline, fromEffect), vector.StaticChange[0], vector.StaticChange[1])
		}
	})

	t.Run("dim", func(t *testing.T) {
		fromLevel, err := mustBrightness(t, 60).Apply(baseline)
		if err != nil {
			t.Fatal(err)
		}
		want := mutate(baseline, int(vector.DimChange[0]), vector.DimChange[1])
		if fromLevel != want {
			t.Fatalf("dim change = %v, want offset %d value %d",
				differingBytes(baseline, fromLevel), vector.DimChange[0], vector.DimChange[1])
		}
	})
}

func TestBrightnessCoversSixTiersWithOneByte(t *testing.T) {
	t.Parallel()
	baseline := baselineProfile()
	current := baseline[brightnessOffset(11)]
	for _, level := range []Brightness{0, 20, 40, 60, 80, 100} {
		changed, err := mustBrightness(t, level).Apply(baseline)
		if err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		status, err := changed.Status()
		if err != nil || status.Brightness != level {
			t.Fatalf("level %d: status = %+v, %v", level, status, err)
		}
		want := []int{brightnessOffset(11)}
		if byte(level/5) == current {
			want = nil
		}
		if offsets := differingBytes(baseline, changed); !reflect.DeepEqual(offsets, want) {
			t.Fatalf("level %d changed offsets %v, want %v", level, offsets, want)
		}
		if changed[brightnessOffset(11)] != byte(level/5) {
			t.Fatalf("level %d stored raw byte %d", level, changed[brightnessOffset(11)])
		}
	}
}

func TestBrightnessUsesTheSlotOfTheSelectedEffect(t *testing.T) {
	t.Parallel()
	baseline := baselineProfile()
	for _, name := range []string{"static", "stars"} {
		effect := mustEffect(t, name)
		selected, err := effect.Apply(baseline)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		changed, err := mustBrightness(t, 80).Apply(selected)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		status, err := changed.Status()
		if err != nil || status.Brightness != 80 || status.Name != name {
			t.Fatalf("%s: status = %+v, %v", name, status, err)
		}
		if offsets := differingBytes(selected, changed); !reflect.DeepEqual(offsets, []int{brightnessOffset(status.Effect)}) {
			t.Fatalf("%s changed offsets %v", name, offsets)
		}
		if changed[brightnessOffset(status.Effect)] != 16 {
			t.Fatalf("%s stored raw byte %d", name, changed[brightnessOffset(status.Effect)])
		}
	}
}

func TestEffectsListedInAscendingIDOrder(t *testing.T) {
	t.Parallel()
	list := Effects()
	if len(list) != 15 {
		t.Fatalf("%d effects, want 15", len(list))
	}
	wantIDs := []EffectID{1, 2, 3, 4, 5, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17}
	for index, effect := range list {
		if effect.ID != wantIDs[index] || effect.Name == "" {
			t.Fatalf("effect %d = %+v, want ID %d", index, effect, wantIDs[index])
		}
	}
	encoded, err := json.Marshal(list[0])
	if err != nil || string(encoded) != `{"id":1,"name":"static"}` {
		t.Fatalf("encoded effect = %s, %v", encoded, err)
	}
}

func TestEachEffectChangesOnlyTheModeByte(t *testing.T) {
	t.Parallel()
	baseline := baselineProfile()
	for _, effect := range Effects() {
		changed, err := mustEffect(t, effect.Name).Apply(baseline)
		if err != nil {
			t.Fatalf("%s: %v", effect.Name, err)
		}
		status, err := changed.Status()
		if err != nil || status.Effect != effect.ID || status.Name != effect.Name {
			t.Fatalf("%s: status = %+v, %v", effect.Name, status, err)
		}
		want := []int{modeOffset}
		if effect.ID == EffectID(baseline[modeOffset]) {
			want = nil
		}
		if offsets := differingBytes(baseline, changed); !reflect.DeepEqual(offsets, want) {
			t.Fatalf("%s changed offsets %v, want %v", effect.Name, offsets, want)
		}
	}
}

func TestNoChangeWhenAlreadyApplied(t *testing.T) {
	t.Parallel()
	baseline := baselineProfile()
	for name, change := range map[string]Change{
		"level":  mustBrightness(t, 100),
		"effect": mustEffect(t, "neon-stream"),
	} {
		changed, err := change.Apply(baseline)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if changed != baseline {
			t.Fatalf("%s modified an already matching profile", name)
		}
	}
}

func TestRejectsLevelsOutsideTheTable(t *testing.T) {
	t.Parallel()
	for _, level := range []Brightness{1, 4, 15, 19, 101, 255} {
		if _, err := BrightnessChange(level); err == nil {
			t.Fatalf("accepted level %d", level)
		}
	}
}

func TestRejectsEffectsOutsideTheTable(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "stroboscope", "Static", "static ", "off", "1"} {
		if _, err := EffectChange(name); err == nil {
			t.Fatalf("accepted effect %q", name)
		}
	}
}

func TestApplyRejectsInvalidProfilesWithoutTouchingThem(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string]Profile{
		"marker":   mutate(baselineProfile(), 127, 0x00),
		"layout":   mutate(baselineProfile(), 0x09, 1),
		"red flag": mutate(baselineProfile(), 0x38, 0x00),
		"mode":     mutate(baselineProfile(), modeOffset, 6),
		"level":    mutate(baselineProfile(), brightnessOffset(11), 3),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			untouched := broken
			if _, err := mustBrightness(t, 60).Apply(broken); err == nil {
				t.Fatal("accepted an invalid profile")
			}
			if broken != untouched {
				t.Fatal("invalid profile was mutated")
			}
		})
	}
}

func TestApplyRejectsZeroChange(t *testing.T) {
	t.Parallel()
	var change Change
	if _, err := change.Apply(baselineProfile()); err == nil {
		t.Fatal("accepted a change that was never built")
	}
}

func TestApplyRefusesDestinationWithInvalidLevel(t *testing.T) {
	t.Parallel()
	baseline := mutate(baselineProfile(), brightnessOffset(1), 0xff)
	if _, err := mustEffect(t, "static").Apply(baseline); err == nil {
		t.Fatal("accepted a destination whose level is out of range")
	}
	if baseline[brightnessOffset(1)] != 0xff {
		t.Fatal("invalid profile was mutated")
	}
}

func TestApplyNeverMutatesItsInput(t *testing.T) {
	t.Parallel()
	baseline := baselineProfile()
	original := baseline
	if _, err := mustBrightness(t, 20).Apply(baseline); err != nil {
		t.Fatal(err)
	}
	if _, err := mustEffect(t, "breathe").Apply(baseline); err != nil {
		t.Fatal(err)
	}
	if baseline != original {
		t.Fatal("input profile mutated")
	}
}
