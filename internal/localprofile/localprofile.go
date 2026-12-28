// Package localprofile encodes and decodes offline local profiles: a small,
// versioned JSON document describing one lighting profile. It is a pure codec
// with no filesystem, no transport and no hardware dependency. The document
// never carries a device frame, a hardware identity or macros, and stays
// distinct from the hardware backup format of internal/engine.
package localprofile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"keyz-elite-400/internal/keyz"
)

// Format identifies this document; it is deliberately different from the
// hardware backup format "keyz-filaire-profile-v1".
const Format = "keyz-local-profile-v1"

// Version is the only accepted document version. Any other value is refused.
const Version = 1

// MaxBytes bounds every document accepted by Import and produced by Export.
const MaxBytes = 1024

// MaxNameBytes bounds Name, which is what keeps Export inside MaxBytes.
const MaxNameBytes = 32

// Name is the short, human-readable identifier of a local profile.
type Name string

// Effect is the name of one RGB effect supported by the device table, as
// listed by keyz.Effects.
type Effect string

// Profile is the offline description of one lighting profile: a short name,
// one supported effect and one supported brightness level.
type Profile struct {
	Name   Name
	Effect Effect
	Level  keyz.Brightness
}

// document is the wire shape; Profile stays free of format and version fields.
type document struct {
	Format  string          `json:"format"`
	Version int             `json:"version"`
	Name    string          `json:"name"`
	Effect  string          `json:"effect"`
	Level   keyz.Brightness `json:"level"`
}

// requiredFields are checked by presence after format and version, which are
// checked by value first so a hardware backup is refused for what it is.
var requiredFields = []string{"name", "effect", "level"}

var allowedFields = map[string]bool{"format": true, "version": true, "name": true, "effect": true, "level": true}

// Validate checks the shared keyz invariants: a supported effect name and one
// of the six brightness tiers.
func (p Profile) Validate() error {
	if err := p.Name.Validate(); err != nil {
		return err
	}
	if _, err := keyz.EffectChange(string(p.Effect)); err != nil {
		return fmt.Errorf("profile effect: %w", err)
	}
	if _, err := keyz.BrightnessChange(p.Level); err != nil {
		return fmt.Errorf("profile level: %w", err)
	}
	return nil
}

// Validate checks the short name: non-empty, trimmed, valid UTF-8, without
// control characters and at most MaxNameBytes long.
func (n Name) Validate() error {
	if n == "" {
		return errors.New("empty profile name")
	}
	if len(n) > MaxNameBytes {
		return fmt.Errorf("profile name of %d bytes, maximum %d", len(n), MaxNameBytes)
	}
	if strings.TrimSpace(string(n)) != string(n) {
		return errors.New("profile name with leading or trailing spaces")
	}
	if !utf8.ValidString(string(n)) {
		return errors.New("profile name is not valid UTF-8")
	}
	if index := strings.IndexFunc(string(n), unsafeNameRune); index >= 0 {
		return fmt.Errorf("profile name with an invisible or control character at index %d", index)
	}
	return nil
}

func unsafeNameRune(r rune) bool {
	return unicode.IsOneOf([]*unicode.RangeTable{unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp}, r)
}

// Export serialises a valid profile. The result is a document accepted back by
// Import and never larger than MaxBytes.
func (p Profile) Export() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(document{
		Format:  Format,
		Version: Version,
		Name:    string(p.Name),
		Effect:  string(p.Effect),
		Level:   p.Level,
	})
	if err != nil {
		return nil, fmt.Errorf("local profile: encoding failed: %w", err)
	}
	if len(raw) > MaxBytes {
		return nil, fmt.Errorf("local profile of %d bytes, maximum %d", len(raw), MaxBytes)
	}
	return raw, nil
}

// Import decodes a document strictly: bounded size, valid JSON object, known
// format and version, every required field present, no unknown field, then the
// shared keyz invariants.
func Import(data []byte) (Profile, error) {
	if len(data) == 0 || len(data) > MaxBytes {
		return Profile{}, fmt.Errorf("local profile of %d bytes, bound 1 to %d", len(data), MaxBytes)
	}
	fields, err := decodeFields(data)
	if err != nil {
		return Profile{}, fmt.Errorf("unreadable local profile: %w", err)
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return Profile{}, fmt.Errorf("unreadable local profile: %w", err)
	}
	if doc.Format == "" {
		return Profile{}, missingField("format")
	}
	if doc.Format != Format {
		return Profile{}, fmt.Errorf("unsupported format %q; expected %q: a hardware backup is not a local profile", doc.Format, Format)
	}
	if doc.Version == 0 {
		return Profile{}, missingField("version")
	}
	if doc.Version != Version {
		return Profile{}, fmt.Errorf("unsupported version %d; expected %d", doc.Version, Version)
	}
	if err := checkFields(fields); err != nil {
		return Profile{}, err
	}
	profile := Profile{Name: Name(doc.Name), Effect: Effect(doc.Effect), Level: doc.Level}
	if err := profile.Validate(); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func decodeFields(data []byte) (map[string]json.RawMessage, error) {
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, errors.New("invalid UTF-8 JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return nil, errors.New("a JSON object is required")
	}
	fields := make(map[string]json.RawMessage, len(allowedFields))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, errors.New("invalid JSON key")
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate JSON key: %q", key)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	return fields, nil
}

// checkFields reports a missing or null required value and any field outside
// the format. Fields are bounded by allowedFields, so a document carrying an
// unexpected key never reaches the domain.
func checkFields(fields map[string]json.RawMessage) error {
	for _, key := range requiredFields {
		raw, ok := fields[key]
		if !ok || string(raw) == "null" {
			return missingField(key)
		}
	}
	for key := range fields {
		if !allowedFields[key] {
			return fmt.Errorf("unknown field: %q", key)
		}
	}
	return nil
}

func missingField(name string) error {
	return fmt.Errorf("missing required field: %q", name)
}
