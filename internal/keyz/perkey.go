package keyz

import (
	"encoding/hex"
	"errors"
	"fmt"
)

// SelfDefine is the mode showing the per-key colors of bank zero.
const SelfDefine EffectID = 19

const (
	selfDefineName  = "self-define"
	customOffset    = 0x09
	bankOffset      = 0x0b
	bankZero        = 0x20
	perKeyHeader    = "\x09\x06\x00\x00\x01\x00\x7a\x01"
	perKeyPlaneSize = 126
)

// KeyID names a key of the AZERTY diagram.
type KeyID string

type Color struct{ R, G, B uint8 }

func (c Color) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "#%02x%02x%02x", c.R, c.G, c.B), nil
}

func (c *Color) UnmarshalText(text []byte) error {
	if len(text) != 7 || text[0] != '#' {
		return errors.New("color must use the #rrggbb form")
	}
	raw, err := hex.DecodeString(string(text[1:]))
	if err != nil {
		return errors.New("color must use the #rrggbb form")
	}
	*c = Color{raw[0], raw[1], raw[2]}
	return nil
}

// Drawing colors every known LED: painted keys, then Background elsewhere.
type Drawing struct {
	Background Color           `json:"background"`
	Keys       map[KeyID]Color `json:"keys"`
}

// Report builds the irreversible write of the bank-zero colors. The keyboard
// offers no reliable way to read the previous ones back.
func (d Drawing) Report() (Report, error) {
	for id := range d.Keys {
		if _, ok := keyLEDs[id]; !ok {
			return Report{}, fmt.Errorf("no LED known for key %q", id)
		}
	}
	report := request(perKeyHeader)
	for id, led := range keyLEDs {
		color, painted := d.Keys[id]
		if !painted {
			color = d.Background
		}
		paint(&report, led, color)
	}
	return report, nil
}

// IsDrawingWrite reports whether report is exactly the one a Drawing builds.
func IsDrawingWrite(report Report) bool {
	drawing := Drawing{Keys: make(map[KeyID]Color, len(keyLEDs))}
	for id, led := range keyLEDs {
		red := len(perKeyHeader) + int(led)
		drawing.Keys[id] = Color{report[red], report[red+perKeyPlaneSize], report[red+2*perKeyPlaneSize]}
	}
	expected, err := drawing.Report()
	return err == nil && report == expected
}

func paint(report *Report, led byte, color Color) {
	red := len(perKeyHeader) + int(led)
	report[red] = color.R
	report[red+perKeyPlaneSize] = color.G
	report[red+2*perKeyPlaneSize] = color.B
}

// WithSelfDefine selects bank zero and keeps every other setting. It refuses a profile
// which could not be written: colors sent before it would be lost for nothing.
func (p Profile) WithSelfDefine() (Profile, error) {
	if _, err := p.Status(); err != nil {
		return Profile{}, err
	}
	target := p.withMode(SelfDefine)
	if _, err := target.Status(); err != nil {
		return Profile{}, err
	}
	return target, nil
}

func (p Profile) withMode(effect EffectID) Profile {
	p[modeOffset] = byte(effect)
	p[customOffset] = 0
	if effect == SelfDefine {
		p[customOffset], p[bankOffset] = 1, bankZero
	}
	return p
}

// effectName rejects any mode, custom flag or bank not observed on hardware.
func (p Profile) effectName() (string, bool) {
	effect := EffectID(p[modeOffset])
	if effect == SelfDefine {
		return selfDefineName, p[customOffset] == 1 && p[bankOffset] == bankZero
	}
	if int(effect) >= len(effects) || p[customOffset] != 0 {
		return "", false
	}
	return effects[effect], effects[effect] != ""
}

// LED indices from the OEM AZERTY layout (KB.ini).
var keyLEDs = map[KeyID]byte{
	"k-esc": 0, "k-f1": 6, "k-f2": 12, "k-f3": 18, "k-f4": 24, "k-f5": 30, "k-f6": 36,
	"k-f7": 42, "k-f8": 48, "k-f9": 54, "k-f10": 60, "k-f11": 66, "k-f12": 72,
	"k-sup2": 1, "k-amp": 7, "k-eacute": 13, "k-dquote": 19, "k-squote": 25, "k-lparen": 31,
	"k-minus": 37, "k-egrave": 43, "k-underscore": 49, "k-ccedilla": 55, "k-agrave": 61,
	"k-rparen": 67, "k-equal": 73, "k-backspace": 79,
	"k-tab": 2, "k-a": 8, "k-z": 14, "k-e": 20, "k-r": 26, "k-t": 32, "k-y": 38, "k-u": 44,
	"k-i": 50, "k-o": 56, "k-p": 62, "k-circumflex": 68, "k-dollar": 74, "k-enter": 81,
	"k-caps": 3, "k-q": 9, "k-s": 15, "k-d": 21, "k-f": 27, "k-g": 33, "k-h": 39, "k-j": 45,
	"k-k": 51, "k-l": 57, "k-m": 63, "k-ugrave": 69, "k-asterisk": 75,
	"k-shift-left": 4, "k-lt": 10, "k-w": 16, "k-x": 22, "k-c": 28, "k-v": 34, "k-b": 40,
	"k-n": 46, "k-comma": 52, "k-semicolon": 58, "k-colon": 64, "k-exclam": 70, "k-shift-right": 82,
	"k-ctrl-left": 5, "k-meta-left": 11, "k-alt-left": 17, "k-space": 35, "k-altgr": 53,
	"k-fn": 59, "k-ctrl-right": 65,
	"k-delete": 78, "k-insert": 90, "k-end": 96,
	"k-up": 88, "k-left": 83, "k-down": 89, "k-right": 95,
	"k-numlock": 91, "k-kp-slash": 97, "k-kp-asterisk": 103, "k-kp-minus": 109,
	"k-kp-7": 92, "k-kp-8": 98, "k-kp-9": 104, "k-kp-plus": 110,
	"k-kp-4": 93, "k-kp-5": 99, "k-kp-6": 105,
	"k-kp-1": 94, "k-kp-2": 100, "k-kp-3": 106, "k-kp-enter": 112,
	"k-kp-0": 101, "k-kp-dot": 107,
}
