package keyz

import (
	"errors"
	"slices"
)

const (
	debounceOffset = 0x03
	sleepOffset    = 0x18

	maxDebounce = 4
	maxSleepRaw = 40 // The highest value of the OEM driver.

	// observedSleep was read on a keyboard never set by the OEM driver.
	observedSleep = 12
)

// sleepValues are the choices of the OEM driver. KEYZ no longer writes them, as
// no effect was seen, but still restores a backup over an earlier change.
var sleepValues = []byte{0, 1, 2, 3, 4, 6, 8, 10, observedSleep, 20, 30, maxSleepRaw}

// PowerSettings are stored in the lighting profile. Debounce is the level
// shown by the OEM driver, from 1 to 5. The meaning of SleepRaw is not
// established.
type PowerSettings struct {
	SleepRaw int `json:"sleep_raw"`
	Debounce int `json:"debounce_level"`
}

func (p Profile) PowerSettings() (PowerSettings, error) {
	if err := p.Validate(); err != nil {
		return PowerSettings{}, err
	}
	if p[sleepOffset] > maxSleepRaw || p[debounceOffset] > maxDebounce {
		return PowerSettings{}, errors.New("unrecognized sleep or debounce value")
	}
	return PowerSettings{SleepRaw: int(p[sleepOffset]), Debounce: int(p[debounceOffset]) + 1}, nil
}

// DebounceChange uses the levels of PowerSettings.
func DebounceChange(level int) (Change, error) {
	if level < 1 || level > maxDebounce+1 {
		return Change{}, errors.New("debounce must be between 1 and 5")
	}
	return Change{kind: changeDebounce, raw: byte(level - 1)}, nil
}

func (c Change) applyDebounce(p Profile) (Profile, error) {
	if !p.knownPower() {
		return Profile{}, errors.New("the current sleep or debounce value could not be restored")
	}
	p[debounceOffset] = c.raw
	return p, nil
}

// differsOnlyInPower also requires values known to be safe on both sides.
func (p Profile) differsOnlyInPower(current Profile) bool {
	known := p.knownPower() && current.knownPower()
	p[sleepOffset], p[debounceOffset] = current[sleepOffset], current[debounceOffset]
	return known && p == current
}

// knownPower is stricter than PowerSettings, which only has to be readable.
func (p Profile) knownPower() bool {
	return p[debounceOffset] <= maxDebounce && slices.Contains(sleepValues, p[sleepOffset])
}
