// Package receiver reads the experimental 2.4 GHz KEYZ protocol.
package receiver

import (
	"errors"
	"fmt"

	"keyz-elite-400/internal/keyz"
)

const (
	reportID    = 0x13
	profileOp   = 0x44
	payloadSize = 14
	frameCount  = (len(keyz.Profile{}) + payloadSize - 1) / payloadSize
)

type Frame [20]byte

// ProfileQuery returns the single read request for bank zero.
func ProfileQuery() Frame { return query(profileOp) }

// query asks for bank zero; the last byte is the sum of the others.
func query(op byte) Frame {
	return Frame{0: reportID, 1: op, 2: 1, 19: reportID + op + 1}
}

// StableProfile requires two complete, independently collected responses.
func StableProfile(first, second []Frame) (keyz.Profile, error) {
	baseline, err := decodeProfile(first)
	if err != nil {
		return keyz.Profile{}, fmt.Errorf("first receiver profile: %w", err)
	}
	current, err := decodeProfile(second)
	if err != nil {
		return keyz.Profile{}, fmt.Errorf("second receiver profile: %w", err)
	}
	if baseline != current {
		return keyz.Profile{}, errors.New("receiver profile changed between reads")
	}
	return baseline, nil
}

func decodeProfile(frames []Frame) (keyz.Profile, error) {
	var profile keyz.Profile
	if len(frames) != frameCount {
		return profile, fmt.Errorf("expected %d receiver fragments, got %d", frameCount, len(frames))
	}
	for index, frame := range frames {
		offset := index * payloadSize
		size := min(payloadSize, len(profile)-offset)
		if err := checkProfileFrame(frame, index); err != nil {
			return keyz.Profile{}, err
		}
		copy(profile[offset:], frame[5:5+size])
	}
	if err := profile.Validate(); err != nil {
		return keyz.Profile{}, err
	}
	return profile, nil
}

func checkProfileFrame(frame Frame, index int) error {
	size := min(payloadSize, len(keyz.Profile{})-index*payloadSize)
	// The output checksum convention was not observed on replies.
	if frame[0] != reportID || frame[1] != profileOp || int(frame[2]&0x7f) != frameCount ||
		int(frame[3]) != index || int(frame[4]&0xf) != size {
		return fmt.Errorf("unexpected receiver fragment at index %d", index)
	}
	return nil
}
