package keyz

import "testing"

func TestPowerSettings(t *testing.T) {
	valid := Profile{debounceOffset: 3, sleepOffset: 4, 126: 0x5a, 127: 0xa5}
	if got, err := valid.PowerSettings(); err != nil || got != (PowerSettings{SleepRaw: 4, Debounce: 4}) {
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

func TestPowerSettingsAreIsolatedAndRestorable(t *testing.T) {
	baseline := baselineProfile()
	// Values read on hardware; 12 is not a choice of the OEM driver.
	baseline[debounceOffset], baseline[sleepOffset] = 0, 12
	slowest, err := DebounceChange(5)
	if err != nil {
		t.Fatal(err)
	}
	debounced := baseline
	debounced[0x03] = 4
	if got, err := slowest.Apply(baseline); err != nil || got != debounced {
		t.Fatalf("debounce: %v", err)
	}
	// Earlier versions could write the sleep value.
	never, longest, both := baseline, baseline, debounced
	never[0x18], longest[0x18], both[0x18] = 0, 40, 10
	for _, current := range []Profile{debounced, never, longest, both} {
		if err := baseline.CanRestoreFrom(current); err != nil {
			t.Fatal(err)
		}
		other := current
		other[0x04]++
		if baseline.CanRestoreFrom(other) == nil {
			t.Fatal("unrelated change accepted")
		}
		effect, err := mustEffect(t, "static").Apply(current)
		if err != nil || baseline.CanRestoreFrom(effect) == nil {
			t.Fatalf("simultaneous lighting change accepted: %v", err)
		}
	}
	for _, raw := range []byte{5, 41} {
		unknown := baseline
		unknown[sleepOffset] = raw
		if unknown.CanRestoreFrom(baseline) == nil || baseline.CanRestoreFrom(unknown) == nil {
			t.Fatalf("sleep value %d accepted", raw)
		}
		if _, err := slowest.Apply(unknown); err == nil {
			t.Fatalf("setting changed next to the unknown sleep value %d", raw)
		}
	}
}
