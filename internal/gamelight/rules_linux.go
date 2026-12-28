// Package gamelight applies a lighting setting while a Steam game runs.
package gamelight

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/keyz"
)

const (
	Format   = "keyz-games-v1"
	maxBytes = 64 << 10
)

// AppID is the number Steam gives to a game.
type AppID uint32

// Rules holds the single setting to apply for each game.
type Rules map[AppID]Setting

// Load reads a games file, which must be a regular file.
func Load(path string) (Rules, error) {
	// O_NONBLOCK keeps a FIFO from hanging the caller.
	file, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("a regular games file is required")
	}
	return Decode(file)
}

// Decode reads a document where each game has an effect name or a brightness.
func Decode(reader io.Reader) (Rules, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read games: %w", err)
	}
	if len(data) > maxBytes {
		return nil, errors.New("games file too large")
	}
	var doc struct {
		Format string                    `json:"format"`
		Games  map[AppID]json.RawMessage `json:"games"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode games: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the games")
	}
	if doc.Format != Format {
		return nil, errors.New("unsupported games format")
	}
	if doc.Games == nil {
		return nil, errors.New("the games are missing")
	}
	rules := make(Rules, len(doc.Games))
	for id, raw := range doc.Games {
		setting, err := parseSetting(raw)
		if err != nil || id == 0 {
			return nil, errors.Join(fmt.Errorf("game %d: an effect name or a brightness of 0, 20, 40, 60, 80 or 100 is required", id), err)
		}
		rules[id] = setting
	}
	return rules, nil
}

// Setting is what one game changes: an effect or, without one, a brightness.
type Setting struct {
	effect string
	level  keyz.Brightness
}

// Change converts the setting to a profile change.
func (s Setting) Change() (keyz.Change, error) {
	if s.effect != "" {
		return keyz.EffectChange(s.effect)
	}
	return keyz.BrightnessChange(s.level)
}

// MarshalJSON writes an effect name or a brightness.
func (s Setting) MarshalJSON() ([]byte, error) {
	if s.effect != "" {
		return json.Marshal(s.effect)
	}
	return json.Marshal(s.level)
}

func parseSetting(raw json.RawMessage) (Setting, error) {
	var setting Setting
	if json.Unmarshal(raw, &setting.effect) != nil {
		if err := json.Unmarshal(raw, &setting.level); err != nil {
			return Setting{}, err
		}
	}
	if string(raw) == "null" || string(raw) == `""` {
		return Setting{}, errors.New("empty setting")
	}
	_, err := setting.Change()
	return setting, err
}

// Encode writes a document which Decode accepts. Equal rules have equal
// documents.
func (r Rules) Encode() ([]byte, error) {
	if r == nil {
		r = Rules{}
	}
	document := struct {
		Format string `json:"format"`
		Games  Rules  `json:"games"`
	}{Format, r}
	raw, err := json.MarshalIndent(document, "", "  ")
	if len(raw) >= maxBytes {
		raw, err = json.Marshal(document)
	}
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if len(raw) > maxBytes {
		return nil, errors.New("too many games")
	}
	return raw, nil
}
