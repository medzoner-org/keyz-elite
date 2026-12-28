package keyz

import "testing"

func TestObserveAnimationReadsOnlyActiveEffect(t *testing.T) {
	for _, tt := range []struct {
		raw  byte
		want AnimationObservation
	}{
		{0, AnimationObservation{Recognized: true}},
		{0x17, AnimationObservation{Raw: 0x17, Speed: 1, Colorful: true, Recognized: true}},
		{0x50, AnimationObservation{Raw: 0x50, Speed: 5, Recognized: true}},
		{0x51, AnimationObservation{Raw: 0x51}},
		{0x67, AnimationObservation{Raw: 0x67}},
	} {
		p := Profile{0x0a: 13, 0x38: 0xff, 0x39: 0xff, 0x3b: 0x57, 0x53: tt.raw, 126: 0x5a, 127: 0xa5}
		got, err := p.ObserveAnimation()
		if err != nil || got != tt.want {
			t.Errorf("raw 0x%02x: got %+v, %v; want %+v", tt.raw, got, err, tt.want)
		}
	}
	if _, err := (Profile{}).ObserveAnimation(); err == nil {
		t.Fatal("invalid layout accepted")
	}
}

func TestCanPreviewAnimationStatesThePreviewRules(t *testing.T) {
	neon := Profile{0x0a: 11, 0x38: 0xff, 0x39: 0xff, 0x4e: 20, 0x4f: 0x17, 126: 0x5a, 127: 0xa5}
	observation, allowed, err := neon.CanPreviewAnimation()
	if err != nil || !allowed || observation.Speed != 1 || !observation.Colorful {
		t.Fatalf("recognized Neon Stream byte: %+v, allowed %t, %v", observation, allowed, err)
	}
	speedZero := neon
	speedZero[0x4f] = 0x00
	unrecognized := neon
	unrecognized[0x4f] = 0x51
	otherEffect := neon
	otherEffect[modeOffset] = 2
	otherEffect[0x3c] = 20
	for _, tt := range []struct {
		name    string
		profile Profile
	}{
		{name: "speed zero", profile: speedZero},
		{name: "unrecognized flag", profile: unrecognized},
		{name: "other effect", profile: otherEffect},
	} {
		if _, allowed, err := tt.profile.CanPreviewAnimation(); err != nil || allowed {
			t.Errorf("%s: allowed %t, %v", tt.name, allowed, err)
		}
	}
	if _, _, err := (Profile{}).CanPreviewAnimation(); err == nil {
		t.Fatal("invalid layout accepted")
	}
}

func TestNeonStreamAnimationChangesCannotBePersistedByGenericRestore(t *testing.T) {
	baseline := Profile{0x0a: 11, 0x38: 0xff, 0x39: 0xff, 0x4e: 20, 0x4f: 0x17, 126: 0x5a, 127: 0xa5}
	speed, err := SpeedPreview(5)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		change Change
		raw    byte
	}{{speed, 0x57}, {ColorfulPreview(false), 0x10}, {ColorfulPreview(true), 0x17}} {
		got, err := tt.change.Apply(baseline)
		want := baseline
		want[0x4f] = tt.raw
		if err != nil || got != want || !tt.change.PreviewOnly() {
			t.Fatalf("want exact animation byte 0x%02x: %v", tt.raw, err)
		}
		if err := baseline.CanRestoreFrom(got); tt.raw != 0x17 && err == nil {
			t.Fatal("generic restore accepted an animation change")
		}
	}
	both := baseline
	both[0x4f] = 0x50
	if err := baseline.CanRestoreFrom(both); err == nil {
		t.Fatal("restoration accepted two animation changes")
	}
	for _, raw := range []byte{0x00, 0x11, 0x67} {
		invalid := baseline
		invalid[0x4f] = raw
		if _, err := speed.Apply(invalid); err == nil {
			t.Errorf("preview accepted unsupported animation byte 0x%02x", raw)
		}
	}
	otherEffect := baseline
	otherEffect[modeOffset] = 2
	if _, err := speed.Apply(otherEffect); err == nil {
		t.Fatal("allowed animation preview for another effect")
	}
}
