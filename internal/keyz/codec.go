// Package keyz implements the wired KEYZ HID protocol.
package keyz

import (
	"bytes"
	"errors"
	"fmt"
)

type Report = [520]byte
type Profile [128]byte
type EffectID byte
type Brightness uint8

type Status struct {
	Effect     EffectID   `json:"effect"`
	Name       string     `json:"name"`
	Brightness Brightness `json:"brightness"`
}

const (
	identityHeader = "\x09\x82\x01\x00\x01\x00\x06\x00"
	identityReply  = identityHeader + "\x06\x00\x00\x00\x00\x40"
	profileHeader  = "\x09\x84\x00\x00\x01\x00\x80\x00"
	writeHeader    = "\x09\x04\x00\x00\x01\x00\x80\x00"
	modeOffset     = 0x0a
	// stateOffset holds 0 or 1. The keyboard changes it by itself, and the OEM
	// profile encoder does not set it. Its meaning is unknown.
	stateOffset = 0x36
)

var effects = [...]string{
	1: "static", 2: "breathe", 3: "rainbow", 4: "flash-away", 5: "raindrops",
	7: "ripples", 8: "stars", 9: "shadow", 10: "snake", 11: "neon-stream",
	12: "reaction", 13: "sine-wave", 15: "windmill", 16: "waterfall", 17: "blossoming",
}

// Query is a report which only asks for a reply: unlike a write, it can be sent
// again. Only this package can build one.
type Query struct{ report Report }

func (q Query) Report() Report { return q.report }

func IdentityQuery() Query { return Query{request(identityHeader)} }
func ProfileQuery() Query  { return Query{request(profileHeader)} }

func request(header string) Report {
	var report Report
	copy(report[:], header)
	return report
}

func ParseIdentity(reply []byte) error {
	if len(reply) > len(Report{}) || !bytes.HasPrefix(reply, []byte(identityReply)) {
		return errors.New("wired KEYZ signature not recognized")
	}
	return nil
}

func ParseProfile(reply []byte) (Profile, error) {
	var profile Profile
	end := len(profileHeader) + len(profile)
	if len(reply) < end || len(reply) > len(Report{}) || !bytes.HasPrefix(reply, []byte(profileHeader)) {
		return profile, fmt.Errorf("incomplete or unexpected profile reply (%d bytes)", len(reply))
	}
	copy(profile[:], reply[len(profileHeader):end])
	if err := profile.Validate(); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func (p Profile) Validate() error {
	if p[126] != 0x5a || p[127] != 0xa5 {
		return errors.New("profile marker missing")
	}
	return nil
}

func WriteReport(p Profile) (Report, error) {
	if _, err := p.Status(); err != nil {
		return Report{}, err
	}
	report := request(writeHeader)
	copy(report[len(writeHeader):], p[:])
	return report, nil
}

// IsQuery reports whether report only asks the wired keyboard for data.
func IsQuery(report Report) bool {
	for _, query := range []Query{IdentityQuery(), ProfileQuery(), KeymapQuery(), MacroQuery()} {
		if report == query.Report() {
			return true
		}
	}
	return false
}

// IsWrite reports whether report is one of the supported changes.
func IsWrite(report Report) bool {
	return IsProfileWrite(report) || IsKeysWrite(report) || IsDrawingWrite(report)
}

// IsProfileWrite reports whether report is exactly the one WriteReport builds for
// a supported profile.
func IsProfileWrite(report Report) bool {
	var profile Profile
	copy(profile[:], report[len(writeHeader):])
	expected, err := WriteReport(profile)
	return err == nil && report == expected
}

func (p Profile) Status() (Status, error) {
	if err := p.Validate(); err != nil {
		return Status{}, err
	}
	effect := EffectID(p[modeOffset])
	name, known := p.effectName()
	if !known || p[0x38] != 0xff || p[0x39] != 0xff {
		return Status{}, errors.New("unrecognized RGB layout or mode")
	}
	raw := p[brightnessOffset(effect)]
	if !validBrightness(raw) {
		return Status{}, errors.New("unrecognized brightness tier")
	}
	return Status{Effect: effect, Name: name, Brightness: Brightness(raw * 5)}, nil
}

func validBrightness(raw byte) bool { return raw <= 20 && raw%4 == 0 }

func brightnessOffset(effect EffectID) int { return 0x3a + 2*(int(effect)-1) }

// WithStateOf keeps the flag which the keyboard manages by itself, so that a
// backup taken before it changed can still be restored.
func (p Profile) WithStateOf(current Profile) Profile {
	if p[stateOffset] <= 1 && current[stateOffset] <= 1 {
		p[stateOffset] = current[stateOffset]
	}
	return p
}

// CanRestoreFrom accepts a lighting change, meaning the effect and the brightness
// of the effects shown before and after it, or a power change. Never both.
func (p Profile) CanRestoreFrom(current Profile) error {
	baseline, err := p.Status()
	if err != nil {
		return err
	}
	status, err := current.Status()
	if err != nil {
		return err
	}
	if p.differsOnlyInPower(current) {
		return nil
	}
	previous, shown := brightnessOffset(baseline.Effect), brightnessOffset(status.Effect)
	if !validBrightness(current[previous]) || !validBrightness(p[shown]) {
		return errors.New("unrecognized brightness tier")
	}
	p = p.withMode(status.Effect)
	p[previous], p[shown] = current[previous], current[shown]
	if p != current {
		return errors.New("the profile differs in other settings; no write performed")
	}
	return nil
}
