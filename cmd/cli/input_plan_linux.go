package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"keyz-elite-400/internal/inputplan"
)

const inputPlanUsage = "Usage: keyz input-plan remap [reverse] | input-plan macro CYCLES CODE:ACTION:DELAY_MS …"

func inputPlanCommand(args []string, out io.Writer) error {
	if len(args) == 1 && args[0] == "remap" || len(args) == 2 && args[0] == "remap" && args[1] == "reverse" {
		plan, err := inputplan.DemoRemap(len(args) == 2)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(plan)
	}
	if len(args) < 3 || len(args) > 2+inputplan.MaxEventsPerCycle || args[0] != "macro" {
		return errors.New(inputPlanUsage)
	}
	cycles, err := strconv.Atoi(args[1])
	if err != nil {
		return errors.New("invalid cycle count")
	}
	events := make([]inputplan.MacroEvent, len(args)-2)
	for i, raw := range args[2:] {
		event, err := parseMacroEvent(raw)
		if err != nil {
			return fmt.Errorf("event %d: %w", i+1, err)
		}
		events[i] = event
	}
	plan, err := inputplan.PlanMacro(events, cycles)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(plan)
}

func parseMacroEvent(raw string) (inputplan.MacroEvent, error) {
	invalid := errors.New("expected format CODE:ACTION:DELAY_MS, action 1 (press) or 0 (release)")
	if len(raw) > len("65535:1:1000") {
		return inputplan.MacroEvent{}, invalid
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 3 || (parts[1] != "0" && parts[1] != "1") {
		return inputplan.MacroEvent{}, invalid
	}
	code, codeErr := strconv.ParseUint(parts[0], 10, 16)
	delay, delayErr := strconv.Atoi(parts[2])
	if codeErr != nil || delayErr != nil {
		return inputplan.MacroEvent{}, invalid
	}
	action := inputplan.Release
	if parts[1] == "1" {
		action = inputplan.Press
	}
	return inputplan.MacroEvent{Code: inputplan.KeyCode(code), Action: action, Delay: inputplan.Milliseconds(delay)}, nil
}
