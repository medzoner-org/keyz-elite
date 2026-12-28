package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/inputplan"
)

func TestInputPlansNeverDiscoverHardware(t *testing.T) {
	t.Setenv(hidpolicy.Environment, "off")
	original := discover
	t.Cleanup(func() { discover = original })
	discover = func() ([]string, error) {
		t.Fatal("the offline plan must not discover hardware")
		return nil, nil
	}

	var out bytes.Buffer
	if err := run(t.Context(), []string{"input-plan", "remap", "reverse"}, &out); err != nil {
		t.Fatal(err)
	}
	var plan inputplan.RemapPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Changes[0].Before != inputplan.KeyF5 || plan.Changes[1].After != inputplan.KeyCapsLock {
		t.Fatalf("unexpected reverse plan: %+v", plan)
	}

	out.Reset()
	if err := run(t.Context(), []string{"input-plan", "macro", "2", "63:1:0", "63:0:100"}, &out); err != nil {
		t.Fatal(err)
	}
	var macro inputplan.MacroPlan
	if err := json.Unmarshal(out.Bytes(), &macro); err != nil {
		t.Fatal(err)
	}
	if macro.Duration != 200 || len(macro.Events) != 4 || macro.Events[3].At != 200 {
		t.Fatalf("unexpected macro plan: %+v", macro)
	}
}

func TestInputPlanRejectsInvalidEventsWithoutPartialOutput(t *testing.T) {
	for _, invalid := range []string{"65599:1:0", "63:2:0", "63:1:-1", "63:1:1001", "63:1:0"} {
		t.Run(invalid, func(t *testing.T) {
			var out bytes.Buffer
			err := run(t.Context(), []string{"input-plan", "macro", "1", invalid}, &out)
			if err == nil || out.Len() != 0 {
				t.Fatalf("partial plan or accepted input: error %v, output %s", err, &out)
			}
		})
	}
}
