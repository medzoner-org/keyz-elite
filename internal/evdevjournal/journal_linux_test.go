package evdevjournal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"keyz-elite-400/internal/inputplan"
)

func referencePlan(t *testing.T) inputplan.RemapPlan {
	t.Helper()
	plan, err := inputplan.DemoRemap(false)
	if err != nil {
		t.Fatalf("DemoRemap() = %v; want a Caps Lock to F5 plan", err)
	}
	return plan
}

const referenceInstance = InstanceID("usb-0000:00:14.0-3:1.0@cycle-7")

// privateRoot creates the 0700 journal root Create requires; t.TempDir does
// not guarantee that mode.
func privateRoot(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "store")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("Mkdir() = %v; want nil", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("Lstat() = %v; want nil", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("root perm = %v, want 0700", info.Mode().Perm())
	}
	return dir
}

func TestCreateThenLoad(t *testing.T) {
	dir := privateRoot(t)
	path := filepath.Join(dir, "recovery.json")
	plan := referencePlan(t)

	if err := Create(path, referenceInstance, plan); err != nil {
		t.Fatalf("Create() = %v; want nil", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat() = %v; want nil", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("journal perm = %v, want 0600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() = %v; want nil", err)
	}
	if len(entries) != 2 || entries[0].Name() != lockName || entries[1].Name() != "recovery.json" {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("root entries = %v, want the lock and journal", names)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() = %v; want nil", err)
	}
	if got.Instance != referenceInstance {
		t.Errorf("instance = %q, want %q", got.Instance, referenceInstance)
	}
	if got.Plan != plan {
		t.Errorf("plan = %+v, want %+v", got.Plan, plan)
	}
}

func TestLoadMissingJournal(t *testing.T) {
	_, err := Load(filepath.Join(privateRoot(t), "recovery.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load() = %v, want a missing file error", err)
	}
}

func TestCreateRejectsInstanceProof(t *testing.T) {
	cases := map[string]InstanceID{
		"empty":             "",
		"surrounding space": " cycle-1",
		"too long":          InstanceID(strings.Repeat("a", maxInstance+1)),
		"path separator":    "usb-1/2",
		"control byte":      "cycle\n1",
		"non ASCII":         "cylcleé",
	}
	for name, instance := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(privateRoot(t), "recovery.json")
			err := Create(path, instance, referencePlan(t))
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Create() = %v, want ErrInvalid", err)
			}
			if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
				t.Errorf("journal was published anyway: %v", statErr)
			}
		})
	}
}

func TestCreateRejectsPlanOutsideReference(t *testing.T) {
	cases := map[string]func(*inputplan.RemapPlan){
		"other scancode": func(plan *inputplan.RemapPlan) {
			plan.ScanCode = inputplan.ScanCode(0x70038)
		},
		"before is not Caps Lock": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Before = inputplan.KeyF5
		},
		"after is not F5": func(plan *inputplan.RemapPlan) {
			plan.Changes[1].After = inputplan.KeyCapsLock
		},
		"identity mapping": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].After = inputplan.KeyCapsLock
		},
		"duplicate interfaces": func(plan *inputplan.RemapPlan) {
			plan.Changes[1].Interface = plan.Changes[0].Interface
		},
		"empty interface": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Interface = ""
		},
		"untrimmed interface": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Interface = " simulation-1"
		},
		"interface path": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Interface = "/dev/input/event1"
		},
		"interface control character": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Interface = "event\n1"
		},
		"oversized interface": func(plan *inputplan.RemapPlan) {
			plan.Changes[0].Interface = inputplan.InterfaceID(strings.Repeat("x", maxInterface+1))
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			plan := referencePlan(t)
			mutate(&plan)
			path := filepath.Join(privateRoot(t), "recovery.json")
			err := Create(path, referenceInstance, plan)
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Create() = %v, want ErrInvalid", err)
			}
			if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
				t.Errorf("journal was published anyway: %v", statErr)
			}
		})
	}
}

func TestCreateRefusesExistingJournal(t *testing.T) {
	dir := privateRoot(t)
	path := filepath.Join(dir, "recovery.json")
	if err := Create(path, referenceInstance, referencePlan(t)); err != nil {
		t.Fatalf("Create() = %v; want nil", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() = %v; want nil", err)
	}
	// A second attempt must fail before any write and keep the record.
	if err := Create(path, "other-cycle", referencePlan(t)); !errors.Is(err, ErrUnresolved) {
		t.Errorf("second Create() = %v, want ErrUnresolved", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() = %v; want nil", err)
	}
	if string(before) != string(after) {
		t.Error("the existing journal was modified")
	}
}

func TestCreateNeverCleansUncertainJournal(t *testing.T) {
	dir := privateRoot(t)
	path := filepath.Join(dir, "recovery.json")
	if err := Create(path, referenceInstance, referencePlan(t)); err != nil {
		t.Fatalf("Create() = %v; want nil", err)
	}
	// A journal this package can no longer read stays untouched.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("Chmod() = %v; want nil", err)
	}
	if err := Create(path, referenceInstance, referencePlan(t)); !errors.Is(err, ErrUnresolved) {
		t.Errorf("Create() = %v, want ErrUnresolved", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat() = %v; want nil", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("journal perm = %v, want it left as 0644", info.Mode().Perm())
	}
}

func TestCreateRefusesSymlinkDestination(t *testing.T) {
	dir := privateRoot(t)
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"format":"other"}`), 0o600); err != nil {
		t.Fatalf("WriteFile() = %v; want nil", err)
	}
	path := filepath.Join(dir, "recovery.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("Symlink() = %v; want nil", err)
	}
	if err := Create(path, referenceInstance, referencePlan(t)); !errors.Is(err, ErrUnresolved) {
		t.Errorf("Create() = %v, want ErrUnresolved", err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile() = %v; want nil", err)
	}
	if string(raw) != `{"format":"other"}` {
		t.Errorf("link target = %q, want it untouched", raw)
	}
}

func TestCreateIsExclusiveUnderConcurrency(t *testing.T) {
	dir := privateRoot(t)
	path := filepath.Join(dir, "recovery.json")
	const attempts = 8
	results := make(chan error, attempts)
	var wg sync.WaitGroup
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- Create(path, referenceInstance, referencePlan(t))
		}()
	}
	wg.Wait()
	close(results)

	created := 0
	for err := range results {
		if err == nil {
			created++
			continue
		}
		if !errors.Is(err, ErrUnresolved) && !errors.Is(err, ErrBusy) {
			t.Errorf("Create() = %v, want nil, ErrBusy or ErrUnresolved", err)
		}
	}
	if created != 1 {
		t.Errorf("created = %d journals, want exactly 1", created)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("Load() = %v; want the single journal readable", err)
	}
}

func TestLoadRejectsCorruptJournal(t *testing.T) {
	cases := map[string]func(t *testing.T) []byte{
		"not json": func(*testing.T) []byte {
			return []byte("{")
		},
		"unknown field": func(t *testing.T) []byte {
			raw, err := json.Marshal(validDocument(t))
			if err != nil {
				t.Fatalf("Marshal() = %v; want nil", err)
			}
			return []byte(strings.Replace(string(raw), "{", `{"extra":1,`, 1))
		},
		"trailing data": func(t *testing.T) []byte {
			raw, err := json.Marshal(validDocument(t))
			if err != nil {
				t.Fatalf("Marshal() = %v; want nil", err)
			}
			return append(raw, []byte("{}")...)
		},
		"other format": func(t *testing.T) []byte {
			doc := validDocument(t)
			doc.Format = "keyz-filaire-profile-v1"
			return marshal(t, doc)
		},
		"future version": func(t *testing.T) []byte {
			doc := validDocument(t)
			doc.Format = "keyz-evdev-recovery-v2"
			return marshal(t, doc)
		},
		"missing instance": func(t *testing.T) []byte {
			doc := validDocument(t)
			doc.Instance = ""
			return marshal(t, doc)
		},
		"wrong scancode": func(t *testing.T) []byte {
			return marshal(t, mutatedDocument(t, func(plan *inputplan.RemapPlan) {
				plan.ScanCode = inputplan.ScanCode(0x70038)
			}))
		},
		"caps lock not remapped": func(t *testing.T) []byte {
			return marshal(t, mutatedDocument(t, func(plan *inputplan.RemapPlan) {
				plan.Changes[0].After = inputplan.KeyCapsLock
			}))
		},
		"duplicate interfaces": func(t *testing.T) []byte {
			return marshal(t, mutatedDocument(t, func(plan *inputplan.RemapPlan) {
				plan.Changes[1].Interface = plan.Changes[0].Interface
			}))
		},
		"missing changes": func(t *testing.T) []byte {
			doc := validDocument(t)
			doc.Plan = []byte(fmt.Sprintf(`{"scan_code":%d}`, referenceScan))
			return marshal(t, doc)
		},
		"too many changes": func(t *testing.T) []byte {
			return fmt.Appendf(nil,
				`{"format":%q,"instance":%q,"plan":{"scan_code":%d,"changes":[{"interface":"a","before":58,"after":63},{"interface":"b","before":58,"after":63},{"interface":"c","before":58,"after":63}]}}`,
				format, referenceInstance, referenceScan)
		},
		"oversized": func(*testing.T) []byte {
			return []byte(strings.Repeat(" ", maxBytes+1))
		},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			dir := privateRoot(t)
			path := filepath.Join(dir, "recovery.json")
			if err := os.WriteFile(path, raw(t), 0o600); err != nil {
				t.Fatalf("WriteFile() = %v; want nil", err)
			}
			if _, err := Load(path); !errors.Is(err, ErrInvalid) {
				t.Errorf("Load() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestLoadRefusesSymbolicLink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "elsewhere.json")
	if err := os.WriteFile(target, marshal(t, validDocument(t)), 0o600); err != nil {
		t.Fatalf("WriteFile() = %v; want nil", err)
	}
	path := filepath.Join(privateRoot(t), "recovery.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("Symlink() = %v; want nil", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrInvalid) {
		t.Errorf("Load() = %v, want ErrInvalid", err)
	}
}

func TestLoadRejectsWidePermissions(t *testing.T) {
	for _, perm := range []os.FileMode{0o644, 0o640, 0o666, 0o400, 0o000} {
		t.Run(perm.String(), func(t *testing.T) {
			dir := privateRoot(t)
			path := filepath.Join(dir, "recovery.json")
			if err := os.WriteFile(path, marshal(t, validDocument(t)), 0o600); err != nil {
				t.Fatalf("WriteFile() = %v; want nil", err)
			}
			if err := os.Chmod(path, perm); err != nil {
				t.Fatalf("Chmod() = %v; want nil", err)
			}
			if _, err := Load(path); !errors.Is(err, ErrInvalid) {
				t.Errorf("Load() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCreateRejectsUnsafeRoot(t *testing.T) {
	for _, perm := range []os.FileMode{0o755, 0o770, 0o777, 0o500} {
		t.Run(perm.String(), func(t *testing.T) {
			dir := privateRoot(t)
			if err := os.Chmod(dir, perm); err != nil {
				t.Fatalf("Chmod() = %v; want nil", err)
			}
			path := filepath.Join(dir, "recovery.json")
			err := Create(path, referenceInstance, referencePlan(t))
			if !errors.Is(err, ErrUnsafe) {
				t.Errorf("Create() = %v, want ErrUnsafe", err)
			}
			if _, statErr := os.Lstat(path); !errors.Is(statErr, fs.ErrNotExist) {
				t.Errorf("journal was published anyway: %v", statErr)
			}
		})
	}
}

func TestAccessDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses discretionary access checks")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "store")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("Mkdir() = %v; want nil", err)
	}
	// Restore before the TempDir cleanup runs.
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })

	path := filepath.Join(dir, "recovery.json")
	if err := os.Chmod(parent, 0); err != nil {
		t.Fatalf("Chmod() = %v; want nil", err)
	}
	if err := Create(path, referenceInstance, referencePlan(t)); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Create() = %v, want a permission error", err)
	}

	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatalf("Chmod() = %v; want nil", err)
	}
	if err := Create(path, referenceInstance, referencePlan(t)); err != nil {
		t.Fatalf("Create() = %v; want nil", err)
	}
	if err := os.Chmod(parent, 0); err != nil {
		t.Fatalf("Chmod() = %v; want nil", err)
	}
	if _, err := Load(path); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Load() = %v, want a permission error", err)
	}
}

func validDocument(t *testing.T) document {
	t.Helper()
	return documentWithPlan(t, referencePlan(t))
}

func mutatedDocument(t *testing.T, mutate func(*inputplan.RemapPlan)) document {
	t.Helper()
	plan := referencePlan(t)
	mutate(&plan)
	return documentWithPlan(t, plan)
}

func documentWithPlan(t *testing.T, plan inputplan.RemapPlan) document {
	t.Helper()
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("Marshal() = %v; want nil", err)
	}
	return document{Format: format, Instance: referenceInstance, Plan: raw}
}

func marshal(t *testing.T, doc document) []byte {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("Marshal() = %v; want nil", err)
	}
	return raw
}
