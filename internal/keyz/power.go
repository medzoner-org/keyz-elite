package keyz

import (
	"errors"
	"fmt"
	"slices"
)

const (
	debounceOffset = 0x03
	sleepOffset    = 0x18

	maxDebounce  = 4
	sleepUnit    = 30 // seconds
	maxSleepUnit = 40 // 20 minutes, the longest choice of the OEM driver.

	// observedSleep was read on a keyboard never set by the OEM driver.
	observedSleep = 12
)

// sleepUnits are the choices of the OEM driver; it stores zero for never.
var sleepUnits = []int{0, 1, 2, 3, 4, 6, 8, 10, 20, 30, maxSleepUnit}

// PowerSettings are stored in the lighting profile. Debounce is the level
// shown by the OEM driver, from 1 to 5; zero sleep means never. The seconds are
// inferred from the choices of that driver, not measured.
type PowerSettings struct {
	SleepRaw     int `json:"sleep_raw"`
	SleepSeconds int `json:"sleep_seconds_inferred"`
	Debounce     int `json:"debounce_level"`
}

func (p Profile) PowerSettings() (PowerSettings, error) {
	if err := p.Validate(); err != nil {
		return PowerSettings{}, err
	}
	if p[sleepOffset] > maxSleepUnit || p[debounceOffset] > maxDebounce {
		return PowerSettings{}, errors.New("unrecognized sleep or debounce value")
	}
	return PowerSettings{SleepRaw: int(p[sleepOffset]), SleepSeconds: int(p[sleepOffset]) * sleepUnit, Debounce: int(p[debounceOffset]) + 1}, nil
}

// SleepChange sets the idle time before sleep in wireless mode; zero is never.
func SleepChange(seconds int) (Change, error) {
	if seconds%sleepUnit != 0 || !slices.Contains(sleepUnits, seconds/sleepUnit) {
		return Change{}, fmt.Errorf("unsupported sleep time: %d s", seconds)
	}
	return Change{kind: changeSleep, raw: byte(seconds / sleepUnit)}, nil
}

// DebounceChange uses the levels of PowerSettings.
func DebounceChange(level int) (Change, error) {
	if level < 1 || level > maxDebounce+1 {
		return Change{}, errors.New("debounce must be between 1 and 5")
	}
	return Change{kind: changeDebounce, raw: byte(level - 1)}, nil
}

func (c Change) applyPower(p Profile) (Profile, error) {
	if !p.knownPower() {
		return Profile{}, errors.New("the current sleep or debounce value could not be restored")
	}
	offset := sleepOffset
	if c.kind == changeDebounce {
		offset = debounceOffset
	}
	p[offset] = c.raw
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
	sleep := int(p[sleepOffset])
	return p[debounceOffset] <= maxDebounce && (sleep == observedSleep || slices.Contains(sleepUnits, sleep))
}
