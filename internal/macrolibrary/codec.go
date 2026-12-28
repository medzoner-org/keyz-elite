// Package macrolibrary defines the portable, offline KEYZ macro document.
// Import and export do not open devices or execute a macro.
package macrolibrary

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"keyz-elite-400/internal/inputplan"
)

const (
	Format           = "keyz-macro-v1"
	MaxDocumentBytes = 8192
	maxNameBytes     = 100
)

type ID string
type Name string

type Macro struct {
	ID     ID                     `json:"id"`
	Name   Name                   `json:"name"`
	Cycles int                    `json:"cycles"`
	Events []inputplan.MacroEvent `json:"events"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

// Event fields which can validly be zero must still be explicit on disk.
type importEvent struct {
	Code   inputplan.KeyCode       `json:"code"`
	Action *inputplan.KeyAction    `json:"action"`
	Delay  *inputplan.Milliseconds `json:"delay_ms"`
}

func Decode(reader io.Reader) (Macro, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxDocumentBytes+1))
	if err != nil {
		return Macro{}, fmt.Errorf("read macro: %w", err)
	}
	if len(data) > MaxDocumentBytes || !utf8.Valid(data) {
		return Macro{}, errors.New("macro document exceeds size or is not UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var doc struct {
		Format string        `json:"format"`
		ID     ID            `json:"id"`
		Name   Name          `json:"name"`
		Cycles int           `json:"cycles"`
		Events []importEvent `json:"events"`
	}
	if err := decoder.Decode(&doc); err != nil {
		return Macro{}, fmt.Errorf("decode macro: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Macro{}, errors.New("unexpected data after macro document")
	}
	if doc.Format != Format || len(doc.Events) > inputplan.MaxEventsPerCycle {
		return Macro{}, errors.New("unsupported macro format or event count")
	}
	macro := Macro{ID: doc.ID, Name: doc.Name, Cycles: doc.Cycles, Events: make([]inputplan.MacroEvent, len(doc.Events))}
	for i, event := range doc.Events {
		if event.Action == nil || event.Delay == nil {
			return Macro{}, fmt.Errorf("event %d: action and delay are required", i+1)
		}
		macro.Events[i] = inputplan.MacroEvent{Code: event.Code, Action: *event.Action, Delay: *event.Delay}
	}
	if err := macro.validate(); err != nil {
		return Macro{}, err
	}
	return macro, nil
}

func Encode(writer io.Writer, macro Macro) error {
	if err := macro.validate(); err != nil {
		return err
	}
	return json.NewEncoder(writer).Encode(struct {
		Format string `json:"format"`
		Macro
	}{Format: Format, Macro: macro})
}

func (m Macro) validate() error {
	if !idPattern.MatchString(string(m.ID)) {
		return errors.New("invalid macro ID")
	}
	name := string(m.Name)
	if name == "" || len(name) > maxNameBytes || !utf8.ValidString(name) || strings.TrimSpace(name) != name || strings.ContainsFunc(name, unicode.IsControl) {
		return errors.New("invalid macro name")
	}
	_, err := inputplan.PlanMacro(m.Events, m.Cycles)
	return err
}
