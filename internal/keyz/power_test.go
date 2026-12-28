package keyz

import "testing"

func TestPowerSettings(t *testing.T) {
	valid := Profile{debounceOffset: 3, sleepOffset: 4, 126: 0x5a, 127: 0xa5}
	if got, err := valid.PowerSettings(); err != nil || got != (PowerSettings{SleepRaw: 4, SleepSeconds: 120, Debounce: 4}) {
		t.Fatalf("%+v, %v", got, err)
	}
	for offset, value := range map[int]byte{debounceOffset: 5, sleepOffset: 41, 127: 0} {
		invalid := valid
		invalid[offset] = value
		if _, err := invalid.PowerSettings(); err == nil {
			t.Fatalf("value %d accepted at %#x", value, offset)
		}
	}
}

func TestPowerChangesAreIsolatedAndRestorable(t *testing.T) {
	baseline := baselineProfile()
	// Values read on hardware; 12 is not a choice of the OEM driver.
	baseline[debounceOffset], baseline[sleepOffset] = 0, 12
	never, err := SleepChange(0)
	if err != nil {
		t.Fatal(err)
	}
	longest, err := SleepChange(1200)
	if err != nil {
		t.Fatal(err)
	}
	slowest, err := DebounceChange(5)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		change Change
		offset int
		raw    byte
	}{{never, 0x18, 0}, {longest, 0x18, 40}, {slowest, 0x03, 4}} {
		want := baseline
		want[tt.offset] = tt.raw
		got, err := tt.change.Apply(baseline)
		if err != nil || got != want {
			t.Fatalf("offset %#x: %v", tt.offset, err)
		}
		if err := baseline.CanRestoreFrom(got); err != nil {
			t.Fatal(err)
		}
		other := got
		other[0x04]++
		if baseline.CanRestoreFrom(other) == nil {
			t.Fatal("unrelated change accepted")
		}
		effect, err := mustEffect(t, "static").Apply(got)
		if err != nil || baseline.CanRestoreFrom(effect) == nil {
			t.Fatalf("simultaneous lighting change accepted: %v", err)
		}
	}
	both := baseline
	both[sleepOffset], both[debounceOffset] = 10, 4
	if err := baseline.CanRestoreFrom(both); err != nil {
		t.Fatalf("two successive power changes: %v", err)
	}
	unlisted := baseline
	unlisted[sleepOffset] = 5
	if unlisted.CanRestoreFrom(baseline) == nil || baseline.CanRestoreFrom(unlisted) == nil {
		t.Fatal("sleep value outside the known list accepted")
	}
	if _, err := never.Apply(unlisted); err == nil {
		t.Fatal("value which cannot be restored overwritten")
	}
	unknown := baseline
	unknown[sleepOffset] = 41
	if _, err := never.Apply(unknown); err == nil || baseline.CanRestoreFrom(unknown) == nil {
		t.Fatal("unrecognized setting overwritten")
	}
}
