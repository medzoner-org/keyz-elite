package keyz

import "errors"

const neonStream EffectID = 11
const colorfulFlag = 7

// AnimationSpeed is the controller's raw speed tier, not a percentage.
type AnimationSpeed uint8

// AnimationObservation decodes the wire fields inferred from the official
// configurator. Recognized describes the encoding, not whether the active
// effect uses these settings. It is not a capability to write them.
type AnimationObservation struct {
	Raw        uint8          `json:"raw"`
	Speed      AnimationSpeed `json:"speed"`
	Colorful   bool           `json:"colorful"`
	Recognized bool           `json:"recognized"`
}

func (p Profile) ObserveAnimation() (AnimationObservation, error) {
	status, err := p.Status()
	if err != nil {
		return AnimationObservation{}, err
	}
	raw := p[brightnessOffset(status.Effect)+1]
	speed, flag := AnimationSpeed(raw>>4), raw&0xf
	if speed > 5 || flag != 0 && flag != colorfulFlag {
		return AnimationObservation{Raw: raw}, nil
	}
	return AnimationObservation{Raw: raw, Speed: speed, Colorful: flag == colorfulFlag, Recognized: true}, nil
}

// CanPreviewAnimation reports whether an animation preview is allowed on the
// profile: the active Neon Stream effect with a recognized speed byte. The
// observation describes the current settings for the caller to display.
func (p Profile) CanPreviewAnimation() (AnimationObservation, bool, error) {
	status, err := p.Status()
	if err != nil {
		return AnimationObservation{}, false, err
	}
	observation, err := p.ObserveAnimation()
	if err != nil {
		return AnimationObservation{}, false, err
	}
	allowed := status.Effect == neonStream && observation.Recognized && observation.Speed > 0
	return observation, allowed, nil
}

func SpeedPreview(speed AnimationSpeed) (Change, error) {
	if speed < 1 || speed > 5 {
		return Change{}, errors.New("speed must be between 1 and 5")
	}
	return Change{kind: changeSpeed, raw: byte(speed) << 4}, nil
}

func ColorfulPreview(enabled bool) Change {
	change := Change{kind: changeColorful}
	if enabled {
		change.raw = colorfulFlag
	}
	return change
}

func (c Change) PreviewOnly() bool { return c.kind == changeSpeed || c.kind == changeColorful }

func (c Change) applyAnimation(p Profile, status Status) (Profile, error) {
	observation, allowed, err := p.CanPreviewAnimation()
	if err != nil {
		return Profile{}, err
	}
	if status.Effect != neonStream {
		return Profile{}, errors.New("animation preview requires the active Neon Stream effect")
	}
	if !allowed {
		return Profile{}, errors.New("animation preview requires a recognized speed between 1 and 5")
	}
	mask := byte(0xf0)
	if c.kind == changeColorful {
		mask = 0x0f
	}
	p[brightnessOffset(neonStream)+1] = observation.Raw&^mask | c.raw
	return p, nil
}
