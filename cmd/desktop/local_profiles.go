package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/localprofile"
	"keyz-elite-400/internal/statedir"
)

const profileLibraryDir = "local-profiles-v1"

// LocalProfiles is an offline Wails binding. The renderer cannot select the
// store, pass a file path, or access keyboard operations through it.
type LocalProfiles struct {
	library  func() (*localprofile.Library, error)
	dialogMu sync.Mutex
	savePath func() (string, error)
	openPath func() (string, error)
}

type LocalRevision struct {
	Revision string              `json:"revision"`
	Name     localprofile.Name   `json:"name"`
	Effect   localprofile.Effect `json:"effect"`
	Level    keyz.Brightness     `json:"level"`
}

type LocalProfileEntry struct {
	ID localprofile.ProfileID `json:"id"`
	LocalRevision
}

func (p *LocalProfiles) List() ([]LocalProfileEntry, error) {
	return profileCall(p, func(l *localprofile.Library) ([]LocalProfileEntry, error) {
		entries, err := l.List()
		if err != nil {
			return nil, err
		}
		result := make([]LocalProfileEntry, 0, len(entries))
		for _, entry := range entries {
			result = append(result, entryDTO(entry))
		}
		return result, nil
	})
}

func (p *LocalProfiles) Create(name localprofile.Name, effect localprofile.Effect, level int) (LocalProfileEntry, error) {
	brightness, err := profileBrightness(effect, level)
	if err != nil {
		return LocalProfileEntry{}, err
	}
	return p.create(localprofile.Profile{Name: name, Effect: effect, Level: brightness})
}

// Import returns nil if the user dismisses the native dialog. The page must not
// open a file dialog by itself: on Windows, Wails exits when WebView2 refuses the
// focus after such a dialog.
func (p *LocalProfiles) Import() (*LocalProfileEntry, error) {
	if !p.dialogMu.TryLock() {
		return nil, localprofile.ErrBusy
	}
	defer p.dialogMu.Unlock()
	if p.openPath == nil {
		return nil, errors.New("local profile open dialog unavailable")
	}
	path, err := p.openPath()
	if err != nil {
		return nil, errors.New("local profile open dialog unavailable")
	}
	if path == "" {
		return nil, nil
	}
	raw, err := readProfileDocument(path)
	if err != nil {
		return nil, err
	}
	profile, err := localprofile.Import(raw)
	if err != nil {
		return nil, err
	}
	entry, err := p.create(profile)
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

// readProfileDocument reads one byte more than allowed, which Import then refuses.
// Its errors never show the path to the page.
func readProfileDocument(path string) ([]byte, error) {
	// Never wait on a special file. Windows ignores this flag.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("the chosen file is not readable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the chosen file is not readable")
	}
	raw, err := io.ReadAll(io.LimitReader(f, localprofile.MaxBytes+1))
	if err != nil {
		return nil, errors.New("the chosen file is not readable")
	}
	return raw, nil
}

func (p *LocalProfiles) Save(id localprofile.ProfileID, base string, effect localprofile.Effect, level int) (LocalProfileEntry, error) {
	brightness, err := profileBrightness(effect, level)
	if err != nil {
		return LocalProfileEntry{}, err
	}
	return entryCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (localprofile.Entry, error) {
		return l.Save(id, revision, effect, brightness)
	})
}

func (p *LocalProfiles) Rename(id localprofile.ProfileID, base string, name localprofile.Name) (LocalProfileEntry, error) {
	if err := name.Validate(); err != nil {
		return LocalProfileEntry{}, err
	}
	return entryCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (localprofile.Entry, error) {
		return l.Rename(id, revision, name)
	})
}

func (p *LocalProfiles) Duplicate(id localprofile.ProfileID, base string, name localprofile.Name) (LocalProfileEntry, error) {
	if err := name.Validate(); err != nil {
		return LocalProfileEntry{}, err
	}
	return entryCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (localprofile.Entry, error) {
		return l.Duplicate(id, revision, name)
	})
}

func (p *LocalProfiles) Delete(id localprofile.ProfileID, base string) error {
	_, err := selectedCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (struct{}, error) {
		return struct{}{}, l.Delete(id, revision)
	})
	return err
}

func (p *LocalProfiles) History(id localprofile.ProfileID) ([]LocalRevision, error) {
	if _, err := localprofile.ParseProfileID(string(id)); err != nil {
		return nil, err
	}
	return profileCall(p, func(l *localprofile.Library) ([]LocalRevision, error) {
		history, err := l.History(id)
		if err != nil {
			return nil, err
		}
		result := make([]LocalRevision, 0, len(history))
		for _, revision := range history {
			result = append(result, revisionDTO(revision))
		}
		return result, nil
	})
}

func (p *LocalProfiles) Restore(id localprofile.ProfileID, base, target string) (LocalProfileEntry, error) {
	targetID, err := localprofile.ParseRevisionID(target)
	if err != nil {
		return LocalProfileEntry{}, err
	}
	return entryCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (localprofile.Entry, error) {
		return l.Restore(id, revision, targetID)
	})
}

// Export returns false if the user dismisses the native save dialog. The
// destination comes only from the dialog and existing files are not replaced.
func (p *LocalProfiles) Export(id localprofile.ProfileID, base string) (bool, error) {
	if !p.dialogMu.TryLock() {
		return false, localprofile.ErrBusy
	}
	defer p.dialogMu.Unlock()
	if p.savePath == nil {
		return false, errors.New("local profile save dialog unavailable")
	}
	profile, err := selectedCall(p, id, base, func(l *localprofile.Library, revision localprofile.RevisionID) (localprofile.Profile, error) {
		return l.Current(id, revision)
	})
	if err != nil {
		return false, err
	}
	path, err := p.savePath()
	if err != nil {
		return false, errors.New("local profile save dialog unavailable")
	}
	if path == "" {
		return false, nil
	}
	destination, err := profileExportDestination(path)
	if err != nil {
		return false, err
	}
	err = profile.ExportFile(destination)
	if errors.Is(err, os.ErrExist) {
		return false, errors.New("choose a new filename; existing files are not replaced")
	}
	if err != nil {
		log.Print("local profile export: file publication failed")
		return false, errors.New("could not confirm export; check the chosen destination")
	}
	return true, nil
}

func profileExportDestination(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("choose an absolute export destination")
	}
	state, err := stateDirectory()
	if err != nil {
		return "", errors.New("private state directory unavailable")
	}
	state, err = filepath.EvalSymlinks(state)
	if err != nil {
		return "", errors.New("private state directory unavailable")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", errors.New("export directory unavailable")
	}
	inside, err := containsDirectory(state, parent)
	if err != nil {
		return "", errors.New("export directory not verified")
	}
	if inside {
		return "", errInsideState
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

// maxStateEntries is far above what KEYZ stores.
const maxStateEntries = 10_000

var errInsideState = errors.New("choose a destination outside the application state directory")

// containsDirectory compares directories, not paths: a network share, a drive alias
// or a mount can give another path to the same directory.
func containsDirectory(tree, dir string) (bool, error) {
	wanted, _, err := readDirectory(dir, 0)
	if err != nil {
		return false, err
	}
	budget := maxStateEntries
	for pending := []string{tree}; len(pending) > 0; {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		info, entries, err := readDirectory(current, budget+1)
		if err != nil {
			return false, err
		}
		if os.SameFile(info, wanted) {
			return true, nil
		}
		if budget -= len(entries); budget < 0 {
			return false, errors.New("too many entries in the state directory")
		}
		for _, entry := range entries {
			if entry.IsDir() {
				pending = append(pending, filepath.Join(current, entry.Name()))
			}
		}
	}
	return false, nil
}

// readDirectory returns the identity of a directory and at most limit entries. On
// Windows, os.Stat may delay the identity, and os.SameFile then takes a failure for
// a difference.
func readDirectory(path string, limit int) (os.FileInfo, []fs.DirEntry, error) {
	d, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer d.Close()
	info, err := d.Stat()
	if err != nil || limit == 0 {
		return info, nil, err
	}
	entries, err := d.ReadDir(limit)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return info, entries, err
}

func (p *LocalProfiles) setDialogs(ctx context.Context) {
	p.dialogMu.Lock()
	defer p.dialogMu.Unlock()
	p.savePath = func() (string, error) {
		return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
			Title:           "Export local lighting profile",
			DefaultFilename: "keyz-local-profile.json",
			Filters:         []runtime.FileFilter{{DisplayName: "JSON profile", Pattern: "*.json"}},
		})
	}
	p.openPath = func() (string, error) {
		return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
			Title:   "Import local lighting profile",
			Filters: []runtime.FileFilter{{DisplayName: "JSON profile", Pattern: "*.json"}},
		})
	}
}

func (p *LocalProfiles) create(profile localprofile.Profile) (LocalProfileEntry, error) {
	if err := profile.Validate(); err != nil {
		return LocalProfileEntry{}, err
	}
	return profileCall(p, func(l *localprofile.Library) (LocalProfileEntry, error) {
		entry, err := l.Create(profile)
		return entryDTO(entry), err
	})
}

func profileBrightness(effect localprofile.Effect, level int) (keyz.Brightness, error) {
	if len(effect) > localprofile.MaxBytes {
		return 0, errors.New("local profile effect is too long")
	}
	if _, err := keyz.EffectChange(string(effect)); err != nil {
		return 0, err
	}
	if level < 0 || level > 100 {
		return 0, errors.New("brightness must be between 0 and 100")
	}
	brightness := keyz.Brightness(level)
	_, err := keyz.BrightnessChange(brightness)
	return brightness, err
}

func desktopProfileLibrary() (*localprofile.Library, error) {
	parent, err := stateDirectory()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(parent, profileLibraryDir)
	if err := statedir.EnsureTree(dir); err != nil {
		return nil, err
	}
	return localprofile.NewLibrary(dir), nil
}

func selectedCall[T any](p *LocalProfiles, id localprofile.ProfileID, base string, run func(*localprofile.Library, localprofile.RevisionID) (T, error)) (T, error) {
	var zero T
	if _, err := localprofile.ParseProfileID(string(id)); err != nil {
		return zero, err
	}
	revision, err := localprofile.ParseRevisionID(base)
	if err != nil {
		return zero, err
	}
	return profileCall(p, func(l *localprofile.Library) (T, error) { return run(l, revision) })
}

func entryCall(p *LocalProfiles, id localprofile.ProfileID, base string, run func(*localprofile.Library, localprofile.RevisionID) (localprofile.Entry, error)) (LocalProfileEntry, error) {
	entry, err := selectedCall(p, id, base, run)
	return entryDTO(entry), err
}

func profileCall[T any](p *LocalProfiles, run func(*localprofile.Library) (T, error)) (T, error) {
	var zero T
	library, err := p.library()
	if err == nil {
		value, err := run(library)
		if err == nil {
			return value, nil
		}
		switch {
		case errors.Is(err, localprofile.ErrUnknownProfile), errors.Is(err, localprofile.ErrUnknownRevision),
			errors.Is(err, localprofile.ErrStaleProfile), errors.Is(err, localprofile.ErrProfileLimit),
			errors.Is(err, localprofile.ErrBusy):
			return zero, err
		}
	}
	log.Print("local profiles: library operation did not complete")
	return zero, errors.New("local profile operation not confirmed; refresh and check the private profile library")
}

func entryDTO(entry localprofile.Entry) LocalProfileEntry {
	return LocalProfileEntry{ID: entry.ID, LocalRevision: revisionDTO(entry.Revision)}
}

func revisionDTO(rev localprofile.Revision) LocalRevision {
	return LocalRevision{Revision: rev.ID.String(), Name: rev.Profile.Name, Effect: rev.Profile.Effect, Level: rev.Profile.Level}
}
