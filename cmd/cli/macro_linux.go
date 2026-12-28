package main

import (
	"encoding/json"
	"errors"
	"io"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/macrolibrary"
)

const macroUsage = "Usage: keyz macro normalize | macro preview (read a v1 JSON document from stdin)"

func macroCommand(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 || (args[0] != "normalize" && args[0] != "preview") {
		return errors.New(macroUsage)
	}
	macro, err := macrolibrary.Decode(in)
	if err != nil {
		return err
	}
	if args[0] == "normalize" {
		return macrolibrary.Encode(out, macro)
	}
	plan, err := inputplan.PlanMacro(macro.Events, macro.Cycles)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(plan)
}
