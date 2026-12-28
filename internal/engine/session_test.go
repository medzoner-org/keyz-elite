package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"keyz-elite-400/internal/keyz"
)

const (
	identifyOp = 0x82
	readOp     = 0x84
	writeOp    = 0x04
)

type fakeDevice struct {
	identity []byte
	profiles []keyz.Profile
	command  keyz.Report
	writes   []keyz.Profile
	writeErr error
	readErr  error
	cancel   context.CancelFunc
	stopRead bool
}

func (d *fakeDevice) Send(ctx context.Context, report keyz.Report) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.command = report
	if report[1] != writeOp {
		return nil
	}
	d.writes = append(d.writes, keyz.Profile(report[8:136]))
	if d.cancel != nil {
		d.cancel()
	}
	return d.writeErr
}

func (d *fakeDevice) Receive(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch d.command[1] {
	case identifyOp:
		return d.identity, nil
	case readOp:
		if len(d.profiles) == 0 {
			return nil, d.readErr
		}
		p := d.profiles[0]
		d.profiles = d.profiles[1:]
		if d.stopRead && len(d.profiles) == 0 {
			d.cancel()
		}
		return append(append([]byte(nil), d.command[:8]...), p[:]...), nil
	default:
		return nil, errors.New("commande inattendue")
	}
}

func fixture() (keyz.Profile, keyz.Profile) {
	baseline := keyz.Profile{10: 11, 0x38: 0xff, 0x39: 0xff, 78: 20, 126: 0x5a, 127: 0xa5}
	current := baseline
	current[78] = 12
	return baseline, current
}

func TestReadRejectsWrongIdentityAndUnstableProfile(t *testing.T) {
	t.Parallel()
	first, second := fixture()
	device := &fakeDevice{profiles: []keyz.Profile{first, second}}
	if _, err := ReadProfile(t.Context(), device); err == nil || len(device.profiles) != 2 {
		t.Fatal("read profile without verified identity")
	}
	device.identity = []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40")
	if _, err := ReadProfile(t.Context(), device); !errors.Is(err, ErrUnstable) {
		t.Fatalf("expected unstable read; got %v", err)
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()
	baseline, current := fixture()
	concurrent := current
	concurrent[3] = 1
	unplugged := errors.New("device disconnected")
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		profiles    []keyz.Profile
		writeErr    error
		readErr     error
		want        error
		cancel      bool
		stopRead    bool
		writes      int
		wantFailure bool
	}{
		{name: "restored", profiles: []keyz.Profile{current, current, current, current, baseline, baseline}, writes: 1},
		{name: "already restored", profiles: []keyz.Profile{baseline, baseline}},
		{name: "unrelated change", profiles: []keyz.Profile{concurrent, concurrent}, wantFailure: true},
		{name: "changed during restore", profiles: []keyz.Profile{current, current, concurrent, concurrent}, want: ErrChanged},
		{name: "removed before write", profiles: []keyz.Profile{current, current}, readErr: unplugged, want: unplugged},
		{name: "removed during write", profiles: []keyz.Profile{current, current, current, current}, writeErr: unplugged, readErr: unplugged, want: unplugged, writes: 1},
		{name: "write ignored", profiles: []keyz.Profile{current, current, current, current, current, current}, writes: 1, wantFailure: true},
		{name: "interrupted before write", profiles: []keyz.Profile{current, current, current, current}, cancel: true, stopRead: true, want: context.Canceled},
		{name: "interrupted after write", profiles: []keyz.Profile{current, current, current, current, baseline, baseline}, cancel: true, want: context.Canceled, writes: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			device := &fakeDevice{
				identity: []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"),
				profiles: tc.profiles, writeErr: tc.writeErr, readErr: tc.readErr, stopRead: tc.stopRead,
			}
			if tc.cancel {
				device.cancel = cancel
			}
			err := Restore(ctx, device, path)
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if (err != nil) != (tc.wantFailure || tc.want != nil) {
				t.Fatalf("unexpected result: %v", err)
			}
			if len(device.writes) != tc.writes {
				t.Fatalf("got %d writes, want %d", len(device.writes), tc.writes)
			}
			if tc.writes == 1 && device.writes[0] != baseline {
				t.Fatal("written profile differs from backup")
			}
			if len(device.profiles) != 0 {
				t.Fatalf("%d expected replies not read", len(device.profiles))
			}
		})
	}
}

func TestBackupPermissionsAndRoundTrip(t *testing.T) {
	t.Parallel()
	baseline, current := fixture()
	dir := t.TempDir()
	path := filepath.Join(dir, "snapshot.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions %o", info.Mode().Perm())
	}
	raw, err := os.ReadFile("../../testdata/hid-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		Backup json.RawMessage `json:"backup"`
	}
	if err := json.Unmarshal(raw, &vector); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(dir, "shared.json")
	if err := os.WriteFile(shared, vector.Backup, 0o600); err != nil {
		t.Fatal(err)
	}
	if loaded, err := loadBackup(shared); err != nil || loaded != baseline {
		t.Fatalf("shared backup format: %v", err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got, want backup
	if err := errors.Join(json.Unmarshal(saved, &got), json.Unmarshal(vector.Backup, &want)); err != nil || got != want {
		t.Fatalf("saved backup differs from shared format: %v", err)
	}
	if err := SaveBackup(path, current); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwriting backup: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("temporary backup not cleaned up: %v, %v", entries, err)
	}
	if loaded, err := loadBackup(path); err != nil || loaded != baseline {
		t.Fatalf("backup round trip: %v", err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadBackup(link); err == nil {
		t.Fatal("read through symlink")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadBackup(path); err == nil {
		t.Fatal("accepted a non-private file")
	}
}

func TestBackupRefusesUnsupportedMode(t *testing.T) {
	profile, _ := fixture()
	profile[10] = 19
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := SaveBackup(path, profile); err == nil {
		t.Fatal("saved unsupported profile")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected backup artifact: %v", err)
	}
}
