package dct

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/localprofile"
)

func record(id uint32) []byte {
	raw := make([]byte, 0x34d4)
	copy(raw, []byte{0x45, 0x12, 0xaa, 0xfc})
	binary.LittleEndian.PutUint32(raw[4:], id)
	return raw
}

func container(selected uint32, records ...[]byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, selected), slices.Concat(records...)...)
}

// respireFile selects the second of two profiles.
func respireFile(effect, brightness byte) []byte {
	profile := record(42)
	profile[0x243c] = effect
	profile[0x2f89] = 5 // Brightness of another effect, must not be used.
	copy(profile[0x2fac:], []byte{1, brightness, 0, 0, 0, 0xff, 0xff})
	return container(42, record(7), profile)
}

func TestImportReadsSelectedRespireAndSixBrightnessTiers(t *testing.T) {
	for index, level := range []keyz.Brightness{0, 20, 40, 60, 80, 100} {
		got, err := Import(respireFile(1, byte(index)), "Éclairage")
		want := localprofile.Profile{Name: "Éclairage", Effect: "breathe", Level: level}
		if err != nil || got != want {
			t.Errorf("tier %d: %+v, %v", index, got, err)
		}
	}
}

func TestImportRefusesInvalidFiles(t *testing.T) {
	tooMany := make([][]byte, 257)
	for i := range tooMany {
		tooMany[i] = record(uint32(i + 1))
	}
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"empty":                {nil, "size"},
		"header only":          {container(7), "size"},
		"truncated":            {container(7, record(7)[:0x34d3]), "size"},
		"macro file":           {make([]byte, 216), "size"},
		"too many profiles":    {container(1, tooMany...), "size"},
		"signature":            {container(7, record(7), make([]byte, 0x34d4)), "signature"},
		"no selection":         {container(0, record(7)), "selected"},
		"unknown selection":    {container(9, record(7)), "selected"},
		"duplicate selection":  {container(7, record(7), record(7)), "ambiguous"},
		"duplicate identifier": {container(7, record(7), record(9), record(9)), "ambiguous"},
		"zero identifier":      {container(7, record(7), record(0)), "ambiguous"},
		"brightness 6":         {respireFile(1, 6), "brightness"},
		"brightness 255":       {respireFile(1, 255), "brightness"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Import(c.data, "Example")
			if err == nil || !strings.Contains(err.Error(), c.want) || got != (localprofile.Profile{}) {
				t.Fatalf("%+v, %v", got, err)
			}
		})
	}
}

func TestImportRefusesOtherEffectsAndInvalidNames(t *testing.T) {
	for _, effect := range []byte{0, 2, 5, 6, 13, 17, 18, 19, 255} {
		if _, err := Import(respireFile(effect, 2), "Example"); err == nil || !strings.Contains(err.Error(), "only Respire") {
			t.Errorf("effect %d: %v", effect, err)
		}
	}
	for _, name := range []localprofile.Name{"", " example", "a\u200db", localprofile.Name(strings.Repeat("é", 17))} {
		if _, err := Import(respireFile(1, 2), name); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
}
