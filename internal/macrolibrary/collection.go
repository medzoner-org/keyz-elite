package macrolibrary

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	CollectionFormat = "keyz-macro-collection-v1"
	MaxMacros        = 16
	maxCollection    = MaxMacros*(MaxDocumentBytes+1) + 128
)

type collectionDocument struct {
	Format string            `json:"format"`
	Macros []json.RawMessage `json:"macros"`
}

// DecodeCollection validates every embedded v1 document before returning any
// macro. It neither persists the result nor acts on it.
func DecodeCollection(reader io.Reader) ([]Macro, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxCollection+1))
	if err != nil {
		return nil, fmt.Errorf("read macro collection: %w", err)
	}
	if len(data) > maxCollection || !utf8.Valid(data) {
		return nil, errors.New("macro collection exceeds size limit or is not UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	doc, err := readEnvelope(decoder)
	if err != nil {
		return nil, fmt.Errorf("decode macro collection: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after macro collection")
	}
	if doc.Format != CollectionFormat || doc.Macros == nil || len(doc.Macros) > MaxMacros {
		return nil, errors.New("unsupported macro collection format or count")
	}
	macros := make([]Macro, 0, len(doc.Macros))
	seen := make(map[ID]struct{}, len(doc.Macros))
	for i, raw := range doc.Macros {
		macro, err := Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("macro %d: %w", i+1, err)
		}
		if err := claimID(seen, macro.ID); err != nil {
			return nil, err
		}
		macros = append(macros, macro)
	}
	return macros, nil
}

func readEnvelope(decoder *json.Decoder) (collectionDocument, error) {
	var doc collectionDocument
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return doc, errors.New("expected collection object")
	}
	seen := make(map[string]struct{}, 2)
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return doc, errors.New("invalid collection field")
		}
		if _, exists := seen[key]; exists {
			return doc, errors.New("duplicate collection field")
		}
		seen[key] = struct{}{}
		var target any
		switch key {
		case "format":
			target = &doc.Format
		case "macros":
			target = &doc.Macros
		default:
			return doc, errors.New("unknown collection field")
		}
		if err := decoder.Decode(target); err != nil {
			return doc, err
		}
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') {
		return doc, errors.New("expected end of collection object")
	}
	return doc, nil
}

// EncodeCollection validates the entire collection before writing the envelope.
func EncodeCollection(writer io.Writer, macros []Macro) error {
	if len(macros) > MaxMacros {
		return errors.New("macro collection exceeds count limit")
	}
	doc := collectionDocument{Format: CollectionFormat, Macros: make([]json.RawMessage, 0, len(macros))}
	seen := make(map[ID]struct{}, len(macros))
	for i, macro := range macros {
		if err := claimID(seen, macro.ID); err != nil {
			return err
		}
		var raw bytes.Buffer
		if err := Encode(&raw, macro); err != nil {
			return fmt.Errorf("macro %d: %w", i+1, err)
		}
		doc.Macros = append(doc.Macros, raw.Bytes())
	}
	return json.NewEncoder(writer).Encode(doc)
}

func claimID(seen map[ID]struct{}, id ID) error {
	if _, exists := seen[id]; exists {
		return errors.New("duplicate macro ID in collection")
	}
	seen[id] = struct{}{}
	return nil
}
