package inputplan_test

import (
	"testing"

	"keyz-elite-400/internal/inputplan"
)

const capsScan inputplan.ScanCode = 0x70039

func keyboardFixture() []inputplan.InterfaceSnapshot {
	return []inputplan.InterfaceSnapshot{
		{ID: "main", Mappings: map[inputplan.ScanCode]inputplan.KeyCode{capsScan: inputplan.KeyCapsLock}},
		{ID: "secondary", Mappings: map[inputplan.ScanCode]inputplan.KeyCode{capsScan: inputplan.KeyCapsLock}},
	}
}

func TestPlanRemap(t *testing.T) {
	interfaces := keyboardFixture()
	const otherScan inputplan.ScanCode = 0x7003e
	interfaces[0].Mappings[otherScan] = inputplan.KeyF5

	plan, err := inputplan.PlanRemap(interfaces, capsScan, inputplan.KeyF5)
	if err != nil {
		t.Fatal(err)
	}
	want := inputplan.RemapPlan{
		ScanCode: capsScan,
		Changes: [2]inputplan.RemapChange{
			{Interface: "main", Before: inputplan.KeyCapsLock, After: inputplan.KeyF5},
			{Interface: "secondary", Before: inputplan.KeyCapsLock, After: inputplan.KeyF5},
		},
	}
	if plan != want {
		t.Fatalf("plan = %+v, want %+v", plan, want)
	}
	if interfaces[0].Mappings[capsScan] != inputplan.KeyCapsLock ||
		interfaces[1].Mappings[capsScan] != inputplan.KeyCapsLock ||
		interfaces[0].Mappings[otherScan] != inputplan.KeyF5 {
		t.Fatal("planning mutated the snapshot")
	}

	// Each interface keeps its own baseline, even if one already has the target.
	interfaces[0].Mappings[capsScan] = inputplan.KeyF5
	plan, err = inputplan.PlanRemap(interfaces, capsScan, inputplan.KeyF5)
	if err != nil {
		t.Fatal(err)
	}
	undo := plan.Reverse()
	want.Changes[0].Before = inputplan.KeyF5
	if undo != want.Reverse() || undo.Reverse() != plan {
		t.Fatalf("plan = %+v, inverse = %+v, want inverse %+v", plan, undo, want.Reverse())
	}
}

func TestPlanRemapRejectsInvalidInput(t *testing.T) {
	valid := keyboardFixture()
	for _, tt := range []struct {
		name       string
		interfaces []inputplan.InterfaceSnapshot
		scan       inputplan.ScanCode
		target     inputplan.KeyCode
	}{
		{"empty", nil, capsScan, inputplan.KeyF5},
		{"one interface", valid[:1], capsScan, inputplan.KeyF5},
		{"three interfaces", append(keyboardFixture(), inputplan.InterfaceSnapshot{ID: "extra"}), capsScan, inputplan.KeyF5},
		{"duplicate identity", []inputplan.InterfaceSnapshot{valid[0], valid[0]}, capsScan, inputplan.KeyF5},
		{"blank identity", []inputplan.InterfaceSnapshot{valid[0], {ID: " ", Mappings: valid[1].Mappings}}, capsScan, inputplan.KeyF5},
		{"missing capability", []inputplan.InterfaceSnapshot{valid[0], {ID: "secondary"}}, capsScan, inputplan.KeyF5},
		{"unsupported original", []inputplan.InterfaceSnapshot{valid[0], {ID: "secondary", Mappings: map[inputplan.ScanCode]inputplan.KeyCode{capsScan: 0}}}, capsScan, inputplan.KeyF5},
		{"unmapped scancode", valid, 0x7003e, inputplan.KeyF5},
		{"reserved target", valid, capsScan, 0},
		{"multimedia target", valid, capsScan, 115},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := inputplan.PlanRemap(tt.interfaces, tt.scan, tt.target)
			if err == nil || plan != (inputplan.RemapPlan{}) {
				t.Fatalf("plan = %+v, error = %v; want error and no plan", plan, err)
			}
		})
	}
}
