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

// sleepValues are the choices of the OEM driver. KEYZ no longer changes
// them or the debounce level, as no effect was established, but still restores a backup
// over an earlier change.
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
