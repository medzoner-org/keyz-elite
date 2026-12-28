package inputplan_test

import (
	"math"
	"reflect"
	"testing"

	"keyz-elite-400/internal/inputplan"
)

func TestPlanMacroOffsets(t *testing.T) {
	events := []inputplan.MacroEvent{
		{Code: inputplan.KeyCapsLock, Action: inputplan.Press, Delay: 10},
		{Code: inputplan.KeyF5, Action: inputplan.Press, Delay: 20},
		{Code: inputplan.KeyF5, Action: inputplan.Release},
		{Code: inputplan.KeyCapsLock, Action: inputplan.Release, Delay: 40},
	}
	plan, err := inputplan.PlanMacro(events, 2)
	if err != nil {
		t.Fatal(err)
	}
	events[0] = inputplan.MacroEvent{}
	want := inputplan.MacroPlan{
		Duration: 140,
		Events: []inputplan.PlannedEvent{
			{Code: inputplan.KeyCapsLock, Action: inputplan.Press, At: 10},
			{Code: inputplan.KeyF5, Action: inputplan.Press, At: 30},
			{Code: inputplan.KeyF5, Action: inputplan.Release, At: 30},
			{Code: inputplan.KeyCapsLock, Action: inputplan.Release, At: 70},
			{Code: inputplan.KeyCapsLock, Action: inputplan.Press, At: 80},
			{Code: inputplan.KeyF5, Action: inputplan.Press, At: 100},
			{Code: inputplan.KeyF5, Action: inputplan.Release, At: 100},
			{Code: inputplan.KeyCapsLock, Action: inputplan.Release, At: 140},
		},
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan = %+v, want %+v", plan, want)
	}
}

func TestPlanMacroLimits(t *testing.T) {
	events := make([]inputplan.MacroEvent, 64)
	for i := 0; i < len(events); i += 2 {
		events[i] = inputplan.MacroEvent{Code: inputplan.KeyF5, Action: inputplan.Press}
		events[i+1] = inputplan.MacroEvent{Code: inputplan.KeyF5, Action: inputplan.Release}
	}
	events[0].Delay = 1000
	events[1].Delay = 666
	plan, err := inputplan.PlanMacro(events, 3)
	if err != nil || len(plan.Events) != 192 || plan.Duration != 4998 {
		t.Fatalf("got %d events, duration %d, error %v; want 192 events in 4998 ms", len(plan.Events), plan.Duration, err)
	}

	events[2].Delay = 834
	plan, err = inputplan.PlanMacro(events, 2)
	if err != nil || len(plan.Events) != 128 || plan.Duration != 5000 || plan.Events[127].At != 5000 {
		t.Fatalf("got %d events, duration %d, error %v; want 128 events ending at 5000 ms", len(plan.Events), plan.Duration, err)
	}
}

func TestPlanMacroRejectsInvalidInput(t *testing.T) {
	press := inputplan.MacroEvent{Code: inputplan.KeyF5, Action: inputplan.Press}
	release := inputplan.MacroEvent{Code: inputplan.KeyF5, Action: inputplan.Release}
	valid := []inputplan.MacroEvent{press, release}
	for _, tt := range []struct {
		name   string
		events []inputplan.MacroEvent
		cycles int
	}{
		{"empty", nil, 1},
		{"too many events", make([]inputplan.MacroEvent, 65), 1},
		{"zero cycles", valid, 0},
		{"negative cycles", valid, -1},
		{"too many cycles", valid, 4},
		{"negative delay", []inputplan.MacroEvent{{Code: inputplan.KeyF5, Action: inputplan.Press, Delay: -1}, release}, 1},
		{"above maximum delay", []inputplan.MacroEvent{press, {Code: inputplan.KeyF5, Action: inputplan.Release, Delay: 1001}}, 1},
		{"huge delay", []inputplan.MacroEvent{press, {Code: inputplan.KeyF5, Action: inputplan.Release, Delay: math.MaxInt}}, 3},
		{"total above maximum", []inputplan.MacroEvent{
			{Code: inputplan.KeyF5, Action: inputplan.Press, Delay: 1000},
			{Code: inputplan.KeyF5, Action: inputplan.Release, Delay: 667},
		}, 3},
		{"unreleased across cycles", []inputplan.MacroEvent{press}, 2},
		{"double press", []inputplan.MacroEvent{press, press, release}, 1},
		{"double release", []inputplan.MacroEvent{press, release, release}, 1},
		{"release of another key", []inputplan.MacroEvent{press, {Code: inputplan.KeyCapsLock, Action: inputplan.Release}}, 1},
		{"autorepeat", []inputplan.MacroEvent{press, {Code: inputplan.KeyF5, Action: 2}, release}, 1},
		{"pointer button", []inputplan.MacroEvent{{Code: 272, Action: inputplan.Press}, {Code: 272, Action: inputplan.Release}}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := inputplan.PlanMacro(tt.events, tt.cycles)
			if err == nil || plan.Events != nil || plan.Duration != 0 {
				t.Fatalf("plan = %+v, error = %v; want error and no plan", plan, err)
			}
		})
	}
}
