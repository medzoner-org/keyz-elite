// Package dct reads the profile.dct file of the official Windows software. It
// is a pure decoder limited to the fields demonstrated by offline tests; see
// docs/protocol/dct-import.md.
package dct

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/localprofile"
)

const (
	headerSize = 4
	recordSize = 0x34d4
	maxRecords = 256 // Local bound, not a documented capacity.
	signature  = 0xfcaa1245

	identifierOffset = 4
	effectOffset     = 0x243c
	// Respire is the second effect; its settings are speed, then brightness.
	respire                 = 1
	respireBrightnessOffset = 0x2fad

	maxBrightness  = 5
	brightnessStep = 20
)

// MaxBytes bounds the file accepted by Import.
const MaxBytes = headerSize + maxRecords*recordSize

type identifier uint32

// Import converts the profile selected in profile.dct into a local profile.
// Only Respire is accepted: no other effect has a demonstrated brightness.
func Import(data []byte, name localprofile.Name) (localprofile.Profile, error) {
	record, err := selected(data)
	if err != nil {
		return localprofile.Profile{}, err
	}
	if effect := record[effectOffset]; effect != respire {
		return localprofile.Profile{}, fmt.Errorf("DCT effect %d is not supported; only Respire can be imported", effect)
	}
	brightness := record[respireBrightnessOffset]
	if brightness > maxBrightness {
		return localprofile.Profile{}, fmt.Errorf("DCT brightness %d is out of range (0 to %d)", brightness, maxBrightness)
	}
	profile := localprofile.Profile{Name: name, Effect: "breathe", Level: keyz.Brightness(brightness * brightnessStep)}
	if err := profile.Validate(); err != nil {
		return localprofile.Profile{}, err
	}
	return profile, nil
}

// selected returns the record named by the header. It never falls back to
// another one when the selection is missing or ambiguous.
func selected(data []byte) ([]byte, error) {
	if len(data) <= headerSize || len(data) > MaxBytes || (len(data)-headerSize)%recordSize != 0 {
		return nil, errors.New("DCT file with an unexpected size")
	}
	records := slices.Collect(slices.Chunk(data[headerSize:], recordSize))
	positions := make(map[identifier]int, len(records))
	for i, record := range records {
		if binary.LittleEndian.Uint32(record) != signature {
			return nil, fmt.Errorf("DCT profile %d has an unexpected signature", i+1)
		}
		id := identifier(binary.LittleEndian.Uint32(record[identifierOffset:]))
		if _, exists := positions[id]; exists || id == 0 {
			return nil, errors.New("DCT profile identifiers are missing or ambiguous")
		}
		positions[id] = i
	}
	position, ok := positions[identifier(binary.LittleEndian.Uint32(data))]
	if !ok {
		return nil, errors.New("no DCT profile is selected")
	}
	return records[position], nil
}
