package evdevjournal

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRecoveryLockAcrossProcesses(t *testing.T) {
	dir := os.Getenv("KEYZ_TEST_LOCK_DIR")
	if dir != "" {
		if _, err := Acquire(dir); !errors.Is(err, ErrBusy) {
			t.Fatalf("second process = %v; want busy", err)
		}
		return
	}
	dir = privateRoot(t)
	lease, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRecoveryLockAcrossProcesses$")
	cmd.Env = append(os.Environ(), "KEYZ_TEST_LOCK_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v: %s", err, out)
	}
	if err := errors.Join(lease.Close(), lease.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, lockName)); err != nil {
		t.Fatalf("lock inode must remain after release: %v", err)
	}
	other, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryLockRejectsUnsafeFile(t *testing.T) {
	for _, link := range []bool{false, true} {
		dir := privateRoot(t)
		path := filepath.Join(dir, lockName)
		target := path
		if link {
			target = filepath.Join(dir, "target")
		}
		if err := os.WriteFile(target, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, 0o644); err != nil {
			t.Fatal(err)
		}
		if link {
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}
		if lease, err := Acquire(dir); err == nil {
			_ = lease.Close()
			t.Fatal("accepted unsafe lock file")
		}
	}
}

func TestFinalizeRefusesReplacementAndClosedLease(t *testing.T) {
	dir := privateRoot(t)
	const name = "recovery.json"
	path := filepath.Join(dir, name)
	plan := referencePlan(t)
	if err := Create(path, referenceInstance, plan); err != nil {
		t.Fatal(err)
	}
	lease, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	if err := Create(path, referenceInstance, plan); !errors.Is(err, ErrBusy) {
		t.Fatalf("standalone creation must respect the held lease: %v", err)
	}
	err = lease.Finalize(name, func(Entry) error {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.WriteFile(path, raw, 0o600)
	})
	if !errors.Is(err, ErrUnsafe) {
		t.Fatalf("finalizing replaced journal with identical contents: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lease.Finalize(name, func(Entry) error {
		t.Fatal("closed lease called verifier")
		return nil
	}); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("finalize on closed lease: %v", err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("replacement must remain intact: %v", err)
	}
}

func TestFinalizeRechecksJournalAndLockAfterVerification(t *testing.T) {
	for _, name := range []string{"journal edited in place", "lock replaced"} {
		t.Run(name, func(t *testing.T) {
			dir := privateRoot(t)
			const filename = "recovery.json"
			path := filepath.Join(dir, filename)
			plan := referencePlan(t)
			if err := Create(path, referenceInstance, plan); err != nil {
				t.Fatal(err)
			}
			lease, err := Acquire(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lease.Close() })
			want := Entry{Instance: referenceInstance, Plan: plan}
			err = lease.Finalize(filename, func(entry Entry) error {
				if entry != want {
					t.Fatalf("verified entry = %+v; want %+v", entry, want)
				}
				if name == "lock replaced" {
					lockPath := filepath.Join(dir, lockName)
					if err := os.Rename(lockPath, filepath.Join(dir, "previous.lock")); err != nil {
						return err
					}
					return os.WriteFile(lockPath, nil, 0o600)
				}
				want.Instance = "different-instance"
				raw, err := encode(want.Instance, plan)
				if err != nil {
					return err
				}
				return os.WriteFile(path, raw, 0o600)
			})
			if !errors.Is(err, ErrUnsafe) {
				t.Fatalf("finalize = %v; want unsafe", err)
			}
			if got, err := Load(path); err != nil || got != want {
				t.Fatalf("preserved journal = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}
