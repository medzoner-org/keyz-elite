package main

import (
	"strings"
	"testing"

	"keyz-elite-400/internal/macrolibrary"
)

func TestNormalizeMacro(t *testing.T) {
	const doc = `{"format":"keyz-macro-v1","id":"demo","name":"Demo","cycles":1,"events":[{"code":63,"action":1,"delay_ms":0},{"code":63,"action":0,"delay_ms":10}]}`
	planner := &InputPlanner{}
	normalized, err := planner.NormalizeMacro(doc)
	if err != nil {
		t.Fatal(err)
	}
	macro, err := macrolibrary.Decode(strings.NewReader(normalized))
	if err != nil || macro.ID != "demo" || len(macro.Events) != 2 || macro.Events[1].Delay != 10 {
		t.Fatalf("normalized document = %+v, %v", macro, err)
	}
	if output, err := planner.NormalizeMacro(doc + "null"); err == nil || output != "" {
		t.Fatal("invalid document was accepted")
	}
}
