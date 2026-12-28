package engine

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"keyz-elite-400/internal/keyz"
)

func TestAnimationCannotBeAppliedPermanently(t *testing.T) {
	if err := ApplyLighting(t.Context(), nil, "", keyz.ColorfulPreview(false)); err == nil || err.Error() != "this change is only supported as a preview" {
		t.Fatalf("expected rejection before backup or device access, got %v", err)
	}
}

func TestAnimationPreviewRollsBackOnlyTheRecordedTarget(t *testing.T) {
	baseline, _ := fixture()
	baseline[79] = 0x17
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	speed, err := keyz.SpeedPreview(5)
	if err != nil {
		t.Fatal(err)
	}
	disconnected := errors.New("keyboard disconnected")
	for _, animation := range []struct {
		name   string
		change keyz.Change
		raw    byte
	}{{"speed", speed, 0x57}, {"colorful", keyz.ColorfulPreview(false), 0x10}} {
		target, other := baseline, baseline
		target[79], other[79] = animation.raw, 0x27
		for _, scenario := range []struct {
			name    string
			cleanup []keyz.Profile
			writes  []keyz.Profile
			err     error
		}{
			{"restored", []keyz.Profile{target, target, baseline, baseline}, []keyz.Profile{target, baseline}, nil},
			{"third state", []keyz.Profile{other, other}, []keyz.Profile{target}, ErrChanged},
			{"restore write not verified", []keyz.Profile{target, target}, []keyz.Profile{target, baseline}, disconnected},
		} {
			t.Run(animation.name+"/"+scenario.name, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				d := &fakeDevice{
					identity: []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"),
					profiles: append([]keyz.Profile{baseline, baseline, target, target}, scenario.cleanup...),
					cancel:   cancel,
					readErr:  disconnected,
				}
				err := PreviewLighting(ctx, d, path, animation.change)
				if !errors.Is(err, context.Canceled) || (scenario.err != nil &&
					(!errors.Is(err, scenario.err) || !strings.Contains(err.Error(), "rollback not confirmed"))) {
					t.Fatalf("unexpected result: %v", err)
				}
				if !slices.Equal(d.writes, scenario.writes) {
					t.Fatal("preview did not write the expected complete profiles")
				}
			})
		}
	}
}

func TestLightingWritesOnlyExpectedProfiles(t *testing.T) {
	baseline, _ := fixture()
	target := baseline
	target[78] = 16
	concurrent := target
	concurrent[3] = 1
	change, err := keyz.BrightnessChange(80)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	writeFailure := errors.New("SET_FEATURE failed")
	for _, tt := range []struct {
		name      string
		replies   []keyz.Profile
		writes    []keyz.Profile
		preview   bool
		interrupt bool
		writeErr  error
		wantErr   error
	}{
		{
			name: "persist", replies: []keyz.Profile{baseline, baseline, target, target},
			writes: []keyz.Profile{target},
		},
		{
			name: "preview", replies: []keyz.Profile{baseline, baseline, target, target, target, target, baseline, baseline},
			writes: []keyz.Profile{target, baseline}, preview: true,
		},
		{
			name: "stale backup", replies: []keyz.Profile{concurrent, concurrent}, wantErr: ErrChanged,
		},
		{
			name:    "concurrent change during preview",
			replies: []keyz.Profile{baseline, baseline, target, target, concurrent, concurrent},
			writes:  []keyz.Profile{target}, preview: true, wantErr: ErrChanged,
		},
		{
			name:    "interrupted mutation",
			replies: []keyz.Profile{baseline, baseline, target, target, target, target, baseline, baseline},
			writes:  []keyz.Profile{target, baseline}, interrupt: true, wantErr: context.Canceled,
		},
		{
			name:    "failed notification but applied",
			replies: []keyz.Profile{baseline, baseline, target, target, target, target, baseline, baseline},
			writes:  []keyz.Profile{target, baseline}, writeErr: writeFailure, wantErr: writeFailure,
		},
		{
			name:    "no overwrite when write failure left a third profile",
			replies: []keyz.Profile{baseline, baseline, concurrent, concurrent, concurrent, concurrent},
			writes:  []keyz.Profile{target}, writeErr: writeFailure, wantErr: ErrChanged,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			device := &fakeDevice{
				identity: []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"),
				profiles: tt.replies, writeErr: tt.writeErr,
			}
			if tt.interrupt {
				device.cancel = cancel
			}
			var duration time.Duration
			if tt.preview {
				duration = time.Millisecond
			}
			err := changeLighting(ctx, device, path, change, duration)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if len(device.profiles) != 0 || len(device.writes) != len(tt.writes) {
				t.Fatalf("%d unread profiles, %d writes (wanted %d)", len(device.profiles), len(device.writes), len(tt.writes))
			}
			for i := range tt.writes {
				if device.writes[i] != tt.writes[i] {
					t.Fatalf("write %d differs from expected profile", i)
				}
			}
		})
	}
}

// Only an explicit restore may keep the flag managed by the keyboard.
func TestUndoAndRollbackRefuseAnotherKeyboardFlag(t *testing.T) {
	baseline, applied := fixture()
	other := applied
	other[0x36] = 1
	path := filepath.Join(t.TempDir(), "backup.json")
	if err := SaveBackup(path, baseline); err != nil {
		t.Fatal(err)
	}
	identity := []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40")
	undo := &fakeDevice{identity: identity, profiles: []keyz.Profile{other, other}}
	if err := UndoLighting(t.Context(), undo, path, baseline, applied); !errors.Is(err, ErrChanged) || len(undo.writes) != 0 {
		t.Fatalf("undo: %v, %d writes", err, len(undo.writes))
	}
	change, err := keyz.BrightnessChange(60)
	if err != nil {
		t.Fatal(err)
	}
	rollback := &fakeDevice{identity: identity, profiles: []keyz.Profile{baseline, baseline, other, other, other, other}}
	if err := ApplyLighting(t.Context(), rollback, path, change); !errors.Is(err, ErrChanged) || !slices.Equal(rollback.writes, []keyz.Profile{applied}) {
		t.Fatalf("rollback: %v, %d writes", err, len(rollback.writes))
	}
}
