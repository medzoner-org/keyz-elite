package keyz

import (
	"errors"
	"fmt"
)

// Change is an isolated, validated modification of one profile field. Build it
// with a validated constructor; the zero value is rejected by Apply.
type Change struct {
	kind   changeKind
	level  Brightness
	effect EffectID
	raw    byte // Stored value of an animation, sleep or debounce change.
}

type changeKind uint8

const (
	changeInvalid changeKind = iota
	changeBrightness
	changeEffect
	changeSpeed
	changeColorful
	changeSleep
	changeDebounce
)

// Effect is one ordinary RGB effect of the device table.
type Effect struct {
	ID   EffectID `json:"id"`
	Name string   `json:"name"`
}

// effectByName indexes the effect table by name, derived from effects so both
// directions stay in sync.
var effectByName = func() map[string]EffectID {
	ids := make(map[string]EffectID, len(effects))
	for id, name := range effects {
		if name == "" {
			continue
		}
		ids[name] = EffectID(id)
	}
	return ids
}()

// Effects lists the ordinary effects ordered by ascending identifier: effects
// is an array, so ranging over it walks the identifiers in ascending order.
func Effects() []Effect {
	list := make([]Effect, 0, len(effectByName))
	for id, name := range effects {
		if name == "" {
			continue
		}
		list = append(list, Effect{ID: EffectID(id), Name: name})
	}
	return list
}

// BrightnessChange rejects any level outside the six supported tiers.
func BrightnessChange(level Brightness) (Change, error) {
	if !validLevel(level) {
		return Change{}, fmt.Errorf("brightness tier out of range: %d %%.", level)
	}
	return Change{kind: changeBrightness, level: level}, nil
}

// EffectChange rejects any name outside the supported table.
func EffectChange(name string) (Change, error) {
	id, ok := effectByName[name]
	if !ok {
		return Change{}, fmt.Errorf("unsupported effect: %q", name)
	}
	return Change{kind: changeEffect, effect: id}, nil
}

// Apply returns profile with only the field of the change modified. The input
// is never mutated and the result differs from it by at most one byte, plus the
// custom flag when leaving per-key colors; an already matching change returns
// the profile untouched.
func (c Change) Apply(profile Profile) (Profile, error) {
	if c.kind == changeInvalid {
		return Profile{}, errors.New("change not built with a supported constructor")
	}
	status, err := profile.Status()
	if err != nil {
		return Profile{}, err
	}
	if c.kind == changeSleep || c.kind == changeDebounce {
		return c.applyPower(profile)
	}
	if c.kind == changeEffect {
		return applyEffect(profile, c.effect)
	}
	if c.PreviewOnly() {
		return c.applyAnimation(profile, status)
	}
	return applyLevel(profile, status, c.level)
}

// applyLevel needs no re-validation: validLevel already guarantees the stored
// raw byte stays inside the accepted table.
func applyLevel(profile Profile, status Status, level Brightness) (Profile, error) {
	if status.Brightness == level {
		return profile, nil
	}
	changed := profile
	changed[brightnessOffset(status.Effect)] = byte(level / 5)
	return changed, nil
}

// applyEffect re-validates the destination because the level slot of the newly
// selected effect carries its own value.
func applyEffect(profile Profile, effect EffectID) (Profile, error) {
	if effect == EffectID(profile[modeOffset]) {
		return profile, nil
	}
	changed := profile.withMode(effect)
	if _, err := changed.Status(); err != nil {
		return Profile{}, err
	}
	return changed, nil
}

func validLevel(level Brightness) bool {
	switch level {
	case 0, 20, 40, 60, 80, 100:
		return true
	}
	return false
}
