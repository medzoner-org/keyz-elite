package receiver

import (
	"testing"

	"keyz-elite-400/internal/keyz"
)

func TestProfileQuery(t *testing.T) {
	if got := ProfileQuery(); got != (Frame{0: 0x13, 1: 0x44, 2: 1, 19: 0x58}) {
		t.Fatal("unexpected read request")
	}
}

func TestStableProfile(t *testing.T) {
	profile := keyz.Profile{10: 11, 126: 0x5a, 127: 0xa5}
	var frames [10]Frame
	for i := range frames {
		offset := i * 14
		size := min(14, len(profile)-offset)
		frames[i] = Frame{0: 0x13, 1: 0x44, 2: 0x8a, 3: byte(i), 4: byte(size)}
		copy(frames[i][5:], profile[offset:offset+size])
	}
	got, err := StableProfile(frames[:], frames[:])
	if err != nil || got != profile {
		t.Fatalf("stable profile rejected: %v", err)
	}
	if _, err := StableProfile(frames[:9], frames[:]); err == nil {
		t.Fatal("incomplete profile accepted")
	}
	for _, tt := range []struct {
		name   string
		mutate func(*[10]Frame)
	}{
		{"duplicate", func(f *[10]Frame) { f[1] = f[0] }},
		{"out of order", func(f *[10]Frame) { f[1], f[2] = f[2], f[1] }},
		{"wrong report", func(f *[10]Frame) { f[0][0] = 9 }},
		{"status bit on opcode", func(f *[10]Frame) { f[0][1] |= 0x80 }},
		{"wrong count", func(f *[10]Frame) { f[0][2] = 9 }},
		{"wrong tail length", func(f *[10]Frame) { f[9][4] = 14 }},
		{"wrong profile marker", func(f *[10]Frame) { f[9][6] = 0 }},
		{"different profile", func(f *[10]Frame) { f[0][5]++ }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := frames
			tt.mutate(&other)
			if _, err := StableProfile(frames[:], other[:]); err == nil {
				t.Fatal("malformed or divergent profile accepted")
			}
		})
	}
}
