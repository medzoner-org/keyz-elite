package evdevjournal

import (
	"errors"
	"testing"
)

func TestIdentifyBindsBootAndBothNodeInstances(t *testing.T) {
	const boot = "82b15506-caf0-4e36-ab53-4f5cc0423f27"
	pair := [2]NodeInstance{{"/sys/devices/keyz/input1", "13:1", 101}, {"/sys/devices/keyz/input2", "13:2", 102}}
	baseline, err := Identify(boot, pair)
	if err != nil || validateInstance(baseline) != nil {
		t.Fatalf("invalid baseline token: %v", err)
	}
	reordered, err := Identify(boot, [2]NodeInstance{pair[1], pair[0]})
	if err != nil || reordered != baseline {
		t.Fatal("discovery order changed the instance proof")
	}
	for _, tc := range []struct {
		name string
		boot string
		pair [2]NodeInstance
	}{
		{"new boot", "82b15506-caf0-4e36-ab53-4f5cc0423f28", pair},
		{"recycled sysfs path", boot, [2]NodeInstance{pair[0], {pair[1].SysfsPath, pair[1].DeviceNumber, 103}}},
		{"new sysfs instance", boot, [2]NodeInstance{pair[0], {"/sys/devices/keyz/input3", pair[1].DeviceNumber, 102}}},
		{"different device number", boot, [2]NodeInstance{pair[0], {pair[1].SysfsPath, "13:3", 102}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Identify(tc.boot, tc.pair)
			if err != nil || got == baseline {
				t.Fatalf("changed boot or node must give a different proof, error: %v", err)
			}
		})
	}
	for _, invalid := range []string{"", "00000000-0000-0000-0000-000000000000", "82b15506-caf0-4e36-ab53-4f5cc0423fx7"} {
		if _, err := Identify(invalid, pair); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid boot ID error = %v", err)
		}
	}
	if _, err := Identify(boot, [2]NodeInstance{pair[0], pair[0]}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate node error = %v", err)
	}
}
