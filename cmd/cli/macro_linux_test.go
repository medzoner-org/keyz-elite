package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/macrolibrary"
)

func TestOfflineMacroCLI(t *testing.T) {
	t.Setenv("KEYZ_HID_MODE", "off")
	const document = `{"format":"keyz-macro-v1","id":"demo","name":"Demo","cycles":2,"events":[{"code":63,"action":1,"delay_ms":0},{"code":63,"action":0,"delay_ms":20}]}`
	var out bytes.Buffer
	if err := runWithInput(t.Context(), []string{"macro", "normalize"}, strings.NewReader(document), &out); err != nil {
		t.Fatal(err)
	}
	macro, err := macrolibrary.Decode(&out)
	if err != nil || macro.ID != "demo" || macro.Cycles != 2 {
		t.Fatalf("normalized macro = %+v, %v", macro, err)
	}
	out.Reset()
	if err := runWithInput(t.Context(), []string{"macro", "preview"}, strings.NewReader(document), &out); err != nil {
		t.Fatal(err)
	}
	var plan inputplan.MacroPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil || plan.Duration != 40 || len(plan.Events) != 4 || plan.Events[2].At != 20 {
		t.Fatalf("preview plan = %+v, %v", plan, err)
	}
	for _, tc := range []struct{ action, data string }{
		{"normalize", document + "{}"}, {"preview", "{}"}, {"execute", document},
	} {
		out.Reset()
		if err := runWithInput(t.Context(), []string{"macro", tc.action}, strings.NewReader(tc.data), &out); err == nil || out.Len() != 0 {
			t.Fatalf("%s: expected refusal without output", tc.action)
		}
	}
}
