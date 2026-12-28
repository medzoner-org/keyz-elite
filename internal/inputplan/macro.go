package inputplan

import "fmt"

// Milliseconds is an integer delay, duration or preview offset.
type Milliseconds int

const (
	MaxEventsPerCycle              = 64
	MaxCycles                      = 3
	MaxEventDelay     Milliseconds = 1000
	MaxMacroDuration  Milliseconds = 5000
)

// KeyAction is an explicit key transition. EV_KEY autorepeat is not accepted.
type KeyAction uint8

const (
	Release KeyAction = 0
	Press   KeyAction = 1
)

// MacroEvent describes a transition and the delay before it, including at the
// start of every cycle.
type MacroEvent struct {
	Code   KeyCode      `json:"code"`
	Action KeyAction    `json:"action"`
	Delay  Milliseconds `json:"delay_ms"`
}

// PlannedEvent is a transition with an offset from the start of the preview.
// Equal offsets retain the sequence's order.
type PlannedEvent struct {
	Code   KeyCode      `json:"code"`
	Action KeyAction    `json:"action"`
	At     Milliseconds `json:"at_ms"`
}

// MacroPlan contains all cycles, expanded in order with absolute offsets.
type MacroPlan struct {
	Events   []PlannedEvent `json:"events"`
	Duration Milliseconds   `json:"duration_ms"`
}

// PlanMacro validates one balanced cycle before expanding it. The output owns
// its events; an invalid sequence yields no partial plan.
func PlanMacro(events []MacroEvent, cycles int) (MacroPlan, error) {
	if len(events) < 1 || len(events) > MaxEventsPerCycle {
		return MacroPlan{}, fmt.Errorf("the macro requires between 1 and %d events per cycle", MaxEventsPerCycle)
	}
	if cycles < 1 || cycles > MaxCycles {
		return MacroPlan{}, fmt.Errorf("the macro requires between 1 and %d cycles", MaxCycles)
	}

	cycleDuration, err := validateCycle(events)
	if err != nil {
		return MacroPlan{}, err
	}
	duration := cycleDuration * Milliseconds(cycles)
	if duration > MaxMacroDuration {
		return MacroPlan{}, fmt.Errorf("the total duration exceeds %d ms", MaxMacroDuration)
	}

	planned := make([]PlannedEvent, len(events)*cycles)
	var at Milliseconds
	for i := range planned {
		event := events[i%len(events)]
		at += event.Delay
		planned[i] = PlannedEvent{Code: event.Code, Action: event.Action, At: at}
	}
	return MacroPlan{Events: planned, Duration: duration}, nil
}

func validateCycle(events []MacroEvent) (Milliseconds, error) {
	held := make(map[KeyCode]bool)
	var duration Milliseconds
	for i, event := range events {
		if event.Delay < 0 || event.Delay > MaxEventDelay {
			return 0, fmt.Errorf("event %d: delay out of range", i+1)
		}
		if !event.Code.supported() {
			return 0, fmt.Errorf("event %d: unsupported key code", i+1)
		}
		switch event.Action {
		case Press:
			if held[event.Code] {
				return 0, fmt.Errorf("event %d: duplicate press", i+1)
			}
			held[event.Code] = true
		case Release:
			if !held[event.Code] {
				return 0, fmt.Errorf("event %d: release without press", i+1)
			}
			delete(held, event.Code)
		default:
			return 0, fmt.Errorf("event %d: unknown action", i+1)
		}
		duration += event.Delay
	}
	if len(held) != 0 {
		return 0, fmt.Errorf("%d key(s) still held at the end of the cycle", len(held))
	}
	return duration, nil
}
