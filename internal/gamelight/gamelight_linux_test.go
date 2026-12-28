package gamelight

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/statedir"
)

func TestDecode(t *testing.T) {
	rules, err := Decode(strings.NewReader(`{"format":"keyz-games-v1","games":{"1091500":"breathe","730":0}}`))
	if err != nil || len(rules) != 2 {
		t.Fatalf("%v, %v", rules, err)
	}
	for _, games := range []string{`null`, `{"70":""}`, `{"0":"static"}`, `{"-1":"static"}`, `{"x":60}`, `{"70":"disco"}`, `{"70":50}`, `{"70":276}`, `{"70":null}`, `{"70":[]}`} {
		if _, err := Decode(strings.NewReader(`{"format":"keyz-games-v1","games":` + games + `}`)); err == nil {
			t.Errorf("accepted %s", games)
		}
	}
	for _, raw := range []string{``, `{"format":"v2","games":{"70":60}}`, `{"format":"keyz-games-v1","games":{"70":60},"x":1}`, `{"format":"keyz-games-v1","games":{"70":60}} {}`, strings.Repeat(" ", maxBytes+1)} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Errorf("accepted %.60q", raw)
		}
	}
}

func TestEncodeKeepsTheRules(t *testing.T) {
	for _, games := range []string{`{}`, `{"70":0,"730":"static"}`} {
		rules, err := Decode(strings.NewReader(`{"format":"keyz-games-v1","games":` + games + `}`))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := rules.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if again, err := Decode(bytes.NewReader(raw)); err != nil || !maps.Equal(again, rules) {
			t.Fatalf("%s: %v, %v", raw, again, err)
		}
	}
}

func TestRunningReadsSteamLaunchers(t *testing.T) {
	proc := t.TempDir()
	for name, args := range map[string][]string{
		"10":   {"/s/steam-launch-wrapper", "--", "/s/reaper", "SteamLaunch", "AppId=1091500", "--", "/g/game"},
		"11":   {"/s/reaper", "SteamLaunch", "AppId=1091500", "--", "/g/game"},
		"12":   {"/s/reaper", "SteamLaunch", "AppId=70", "--", "/g/hl"},
		"13":   {"grep", "SteamLaunch", "AppId=440", "--"},
		"14":   {"/s/reaper", "SteamLaunch", "AppId=44"},
		"18":   {"vim", "/s/reaper", "SteamLaunch", "AppId=45", "--"},
		"19":   {"/s/reaper", "SteamLaunch", "AppId=730", "--", "/g/cs2", "SteamLaunch"},
		"15":   {"/s/reaper", "SteamLaunch", "AppId=0", "--"},
		"16":   {"SteamLaunch", "AppId=5", "--"},
		"self": {"/s/reaper", "SteamLaunch", "AppId=9", "--"},
	} {
		if err := os.Mkdir(filepath.Join(proc, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, name, "cmdline"), []byte(strings.Join(args, "\x00")+"\x00"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(proc, "17"), 0o700); err != nil {
		t.Fatal(err)
	}
	games, err := Running(proc)
	if err != nil || !slices.Equal(games, []AppID{70, 730, 1091500}) {
		t.Fatalf("%v, %v", games, err)
	}
}

type fakeKeyboard struct {
	request     keyz.Report
	profile     keyz.Profile
	writes      int
	unavailable bool
	ignoreWrite bool
	garble      bool
	onRead      func(read int)
	reads       int
}

func (k *fakeKeyboard) Send(_ context.Context, report keyz.Report) error {
	k.request = report
	if report[1] != 0x04 {
		return nil
	}
	k.writes++
	if !k.ignoreWrite {
		copy(k.profile[:], report[8:136])
	}
	if k.garble {
		k.profile[78] = 4
	}
	return nil
}

func (k *fakeKeyboard) Receive(context.Context) ([]byte, error) {
	if k.request == keyz.IdentityQuery().Report() {
		return []byte("\x09\x82\x01\x00\x01\x00\x06\x00\x06\x00\x00\x00\x00\x40"), nil
	}
	k.reads++
	if k.onRead != nil {
		k.onRead(k.reads)
	}
	return append(slices.Clone(k.request[:8]), k.profile[:]...), nil
}

type bench struct {
	*Watcher
	t        *testing.T
	keyboard *fakeKeyboard
	running  []AppID
	log      bytes.Buffer
}

// Neon Stream at 80 %, breathe at 100 %.
var original = keyz.Profile{10: 11, 0x36: 1, 0x38: 0xff, 0x39: 0xff, 0x3c: 20, 78: 16, 126: 0x5a, 127: 0xa5}

func newBench(t *testing.T) *bench {
	t.Helper()
	rules, err := Decode(strings.NewReader(`{"format":"keyz-games-v1","games":{"70":"breathe","730":20}}`))
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, keyboard: &fakeKeyboard{profile: original}}
	b.Watcher = &Watcher{Rules: rules, Dir: t.TempDir(), Log: &b.log,
		Running: func() ([]AppID, error) { return b.running, nil },
		Keyboard: func(_ context.Context, use func(engine.Transport) error) error {
			if b.keyboard.unavailable {
				return errors.New("unplugged")
			}
			return use(b.keyboard)
		}}
	return b
}

func (b *bench) play(games ...AppID) {
	b.t.Helper()
	b.running = games
	if err := b.step(b.t.Context()); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) expect(profile keyz.Profile, writes, saved int) {
	b.t.Helper()
	files, err := filepath.Glob(filepath.Join(b.Dir, "*.json"))
	if err != nil || b.keyboard.profile != profile || b.keyboard.writes != writes || len(files) != saved {
		b.t.Fatalf("mode %d, %d writes, saved %v\n%s", b.keyboard.profile[10], b.keyboard.writes, files, &b.log)
	}
}

func with(profile keyz.Profile, offset int, value byte) keyz.Profile {
	profile[offset] = value
	return profile
}

func TestGameLightingIsAppliedOnceThenRestored(t *testing.T) {
	b := newBench(t)
	breathe := with(original, 10, 2)
	b.play(440)
	b.expect(original, 0, 0)
	b.play(70, 440)
	b.play(70)
	b.play(70, 730) // The first game keeps its lighting.
	b.expect(breathe, 1, 1)
	b.play(730)
	b.expect(with(original, 78, 4), 3, 1)
	b.keyboard.profile[0x36] = 0 // Changed by the keyboard itself.
	b.play()
	b.expect(with(original, 0x36, 0), 4, 0)
}

func TestRulesAreReloadedOnlyBetweenGames(t *testing.T) {
	b := newBench(t)
	next, err := Decode(strings.NewReader(`{"format":"keyz-games-v1","games":{"70":"static"}}`))
	if err != nil {
		t.Fatal(err)
	}
	b.play(70)
	loaded := error(nil)
	b.Load = func() (Rules, error) { return next, loaded }
	b.play(70) // The running game keeps its lighting.
	b.expect(with(original, 10, 2), 1, 1)
	b.play()
	b.play(70)
	b.expect(with(original, 10, 1), 3, 1)
	b.play()
	loaded = errors.New("damaged")
	b.play(70)
	b.expect(with(original, 10, 1), 5, 1)
}

func TestEncodeCompactsALargeDocument(t *testing.T) {
	rules := Rules{}
	for id := range AppID(maxBytes / 24) {
		rules[id+1_000_000_000] = Setting{effect: "static"}
	}
	raw, err := rules.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Decode(bytes.NewReader(raw)); err != nil || len(again) != len(rules) {
		t.Fatalf("%d of %d, %v", len(again), len(rules), err)
	}
}

func TestEncodeRefusesWhatDecodeWouldRefuse(t *testing.T) {
	rules := Rules{}
	for id := range AppID(maxBytes / 20) {
		rules[id+1_000_000_000] = Setting{effect: "static"}
	}
	if _, err := rules.Encode(); err == nil {
		t.Fatal("oversized document accepted")
	}
}

func TestReleasedLightingIsNeverRestored(t *testing.T) {
	// Kept as the game set it, or changed.
	for _, kept := range []keyz.Profile{with(original, 10, 2), with(original, 10, 1)} {
		b := newBench(t)
		b.play(70)
		b.keyboard.profile = kept
		path := filepath.Join(t.TempDir(), "before.json")
		if err := Release(b.Dir, path, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		if raw, err := os.ReadFile(path); err != nil || !strings.Contains(string(raw), hex.EncodeToString(original[:])) {
			t.Fatalf("pre-game lighting lost: %v", err)
		}
		b.play(70)
		b.play()
		b.expect(kept, 1, 0)
		if err := Release(b.Dir, path, func() error { return nil }); err != nil {
			t.Fatal(err) // Nothing to release.
		}
	}
}

func TestUserChangeDuringTheGameIsKept(t *testing.T) {
	b := newBench(t)
	b.play(70)
	b.keyboard.profile[10] = 1
	changed := b.keyboard.profile
	changed[0x3a] = 20
	b.keyboard.profile = changed
	b.play()
	b.expect(changed, 1, 0)
}

func TestLightingIsRestoredAfterACrashOrReplug(t *testing.T) {
	b := newBench(t)
	b.play(70)
	b.active = 0 // A new process only finds the journal.
	b.keyboard.unavailable = true
	for range 2 * maxRestoreWrites {
		b.play()
	}
	b.expect(with(original, 10, 2), 1, 1)
	b.keyboard.unavailable = false
	b.play()
	b.expect(original, 2, 0)
}

func TestUnavailableKeyboardIsRetriedWhileTheGameRuns(t *testing.T) {
	b := newBench(t)
	b.keyboard.unavailable = true
	b.play(70)
	b.play(70)
	b.expect(original, 0, 0)
	if got := strings.Count(b.log.String(), "unplugged"); got != 1 {
		t.Fatalf("logged %d times", got)
	}
	b.keyboard.unavailable = false
	b.play(70)
	b.expect(with(original, 10, 2), 1, 1)
}

func TestUnconfirmedWritesAreBounded(t *testing.T) {
	b := newBench(t)
	b.keyboard.ignoreWrite = true
	b.play(70)
	b.play(70)
	b.expect(original, 1, 1)
	b.play()
	b.expect(original, 1, 0)

	b.keyboard.ignoreWrite = false
	b.play(70)
	b.keyboard.ignoreWrite = true
	b.running = nil
	var err error
	for range maxRestoreWrites {
		if err != nil {
			t.Fatal("stopped too early")
		}
		err = b.step(t.Context())
	}
	if !errors.Is(err, errNotConfirmed) {
		t.Fatal(err)
	}
	b.expect(with(original, 10, 2), 2+maxRestoreWrites, 1)
	if err := b.step(t.Context()); !errors.Is(err, errNotConfirmed) || b.keyboard.writes != 2+maxRestoreWrites {
		t.Fatalf("wrote again: %v", err)
	}
}

// The user picks the game's own effect just before the write.
func TestUserChangeBeforeTheWriteIsNotUndone(t *testing.T) {
	b := newBench(t)
	breathe := with(original, 10, 2)
	b.keyboard.onRead = func(read int) {
		if read == 3 {
			b.keyboard.profile = breathe
		}
	}
	b.play(70)
	b.expect(breathe, 0, 0)
	b.play()
	b.expect(breathe, 0, 0)
}

func TestCancellationBeforeTheWriteLeavesNoJournal(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithCancel(t.Context())
	b.keyboard.onRead = func(read int) {
		if read == 4 {
			cancel()
		}
	}
	b.running = []AppID{70}
	if err := b.step(ctx); err != nil {
		t.Fatal(err)
	}
	b.expect(original, 0, 0)
}

func TestFlagFlipsDuringRestore(t *testing.T) {
	for flip := 1; flip <= 4; flip++ {
		b := newBench(t)
		b.play(70)
		b.keyboard.reads = 0
		b.keyboard.onRead = func(read int) {
			if read == flip {
				b.keyboard.profile[0x36] ^= 1
			}
		}
		b.play()
		b.play()
		b.expect(with(original, 0x36, 0), 2, 0)
	}
}

func TestUnknownLightingAfterAnUnconfirmedWriteKeepsTheOriginal(t *testing.T) {
	b := newBench(t)
	entry := journal{original: original, applied: with(original, 10, 2)}
	if err := entry.save(b.Dir); err != nil {
		t.Fatal(err)
	}
	other := with(original, 78, 4)
	b.keyboard.profile = other
	b.play()
	b.expect(other, 0, 1)
	if !statedir.RecoveryPending(b.Dir) {
		t.Fatal("original not kept")
	}
	b.play(70) // Blocked until the user resolves it.
	b.expect(other, 0, 1)
}

func TestFailedRestoreKeepsTheOriginalAfterARestart(t *testing.T) {
	b := newBench(t)
	b.play(70)
	b.keyboard.garble = true
	b.play()
	garbled := with(original, 78, 4)
	b.expect(garbled, 2, 1)
	b.active, b.restoreWrites = 0, 0 // A new process.
	b.play()
	b.expect(garbled, 2, 1)
	if !statedir.RecoveryPending(b.Dir) {
		t.Fatal("original lost")
	}
}

func TestRestoreChecksTheKeyboardAfterSavingItsJournal(t *testing.T) {
	b := newBench(t)
	b.play(70)
	b.keyboard.reads = 0
	other := with(original, 78, 4)
	b.keyboard.onRead = func(read int) {
		if read != 1 {
			return
		}
		if saved, err := loadJournal(b.Dir); err != nil || saved.confirmed {
			t.Errorf("journal not updated before the check: %+v, %v", saved.confirmed, err)
		}
		b.keyboard.profile = other // The user acts during the save.
	}
	b.play()
	b.expect(other, 1, 0)
}

func TestUserChangeBetweenTheRestoreReadsIsKept(t *testing.T) {
	b := newBench(t)
	b.play(70)
	b.keyboard.reads = 0
	other := with(original, 78, 4)
	b.keyboard.onRead = func(read int) {
		if read == 2 {
			b.keyboard.profile = other
		}
	}
	b.play()
	b.expect(other, 1, 1)
	b.play()
	b.expect(other, 1, 0) // Neither a journal nor a recovery backup.
}

func TestRestoreWaitsForAPendingDesktopChange(t *testing.T) {
	b := newBench(t)
	b.play(70)
	game := b.keyboard.profile
	pending := filepath.Join(b.Dir, statedir.RecoveryBackupName)
	if err := engine.SaveBackup(pending, game); err != nil {
		t.Fatal(err)
	}
	b.keyboard.profile = with(game, 0x3c, 4)
	b.play()
	b.expect(with(game, 0x3c, 4), 1, 2)
	// The desktop undoes its change, back to the game lighting.
	b.keyboard.profile = game
	if err := os.Remove(pending); err != nil {
		t.Fatal(err)
	}
	b.play()
	b.expect(original, 2, 0)
}

func TestScanFailureNeitherStopsNorBlocksRecovery(t *testing.T) {
	b := newBench(t)
	b.play(70)
	scan := b.Running
	b.Running = func() ([]AppID, error) { return nil, errors.New("scan failed") }
	b.play()
	b.expect(with(original, 10, 2), 1, 1)
	b.active = 0
	b.play()
	b.expect(original, 2, 0)
	b.Running = scan
}

func TestDamagedJournalIsKept(t *testing.T) {
	b := newBench(t)
	if err := os.WriteFile(filepath.Join(b.Dir, journalName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.play(70)
	b.expect(original, 0, 1)
}

func TestStopRestoresAndOnlyOneWatcherRuns(t *testing.T) {
	b := newBench(t)
	b.running = []AppID{70}
	ctx, cancel := context.WithCancel(t.Context())
	polled := 0
	b.Running = func() ([]AppID, error) {
		polled++
		if polled == 2 {
			second := Watcher{Dir: b.Dir, Log: &bytes.Buffer{}}
			if err := second.Run(ctx); !errors.Is(err, ErrRunning) {
				t.Errorf("second watcher: %v", err)
			}
			cancel()
		}
		return b.running, nil
	}
	if err := b.Run(ctx); err != nil {
		t.Fatal(err)
	}
	b.expect(original, 2, 0)
}
