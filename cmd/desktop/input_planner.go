package main

import (
	"bytes"
	"strings"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/macrolibrary"
)

// InputPlanner exposes offline planning and local macro storage, without device handles.
type InputPlanner struct{}

func (*InputPlanner) RemapDemo(reverse bool) (inputplan.RemapPlan, error) {
	return inputplan.DemoRemap(reverse)
}

func (*InputPlanner) Macro(events []inputplan.MacroEvent, cycles int) (inputplan.MacroPlan, error) {
	return inputplan.PlanMacro(events, cycles)
}

// NormalizeMacro validates a portable document and re-encodes it offline.
func (*InputPlanner) NormalizeMacro(document string) (string, error) {
	macro, err := macrolibrary.Decode(strings.NewReader(document))
	if err != nil {
		return "", err
	}
	return encodeMacro(macro)
}

func encodeMacro(macro macrolibrary.Macro) (string, error) {
	var out bytes.Buffer
	if err := macrolibrary.Encode(&out, macro); err != nil {
		return "", err
	}
	return out.String(), nil
}
