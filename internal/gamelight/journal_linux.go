package gamelight

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/engine"
	"keyz-elite-400/internal/keyz"
)

const (
	journalName   = "game-lighting.json"
	journalFormat = "keyz-game-lighting-v1"
	journalLimit  = 4 << 10
)

// journal is saved before the keyboard is changed. Confirmed means that the
// applied lighting was read back: any later difference is the user's choice.
type journal struct {
	original, applied keyz.Profile
	confirmed         bool
}

type journalDocument struct {
	Format    string `json:"format"`
	Original  []byte `json:"original"`
	Applied   []byte `json:"applied"`
	Confirmed bool   `json:"confirmed"`
}

// save replaces the whole journal atomically.
func (j journal) save(dir string) (err error) {
	raw, err := json.Marshal(journalDocument{journalFormat, j.original[:], j.applied[:], j.confirmed})
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".game-lighting.*")
	if err != nil {
		return fmt.Errorf("save game lighting: %w", err)
	}
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return errors.Join(fmt.Errorf("save game lighting: %w", err), os.Remove(file.Name()))
	}
	if err := os.Rename(file.Name(), filepath.Join(dir, journalName)); err != nil {
		return errors.Join(fmt.Errorf("save game lighting: %w", err), os.Remove(file.Name()))
	}
	return syncDir(dir)
}

func loadJournal(dir string) (journal, error) {
	file, err := os.OpenFile(filepath.Join(dir, journalName), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return journal{}, fmt.Errorf("saved game lighting: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return journal{}, errors.Join(errors.New("saved game lighting is not a regular file"), err)
	}
	raw, err := io.ReadAll(io.LimitReader(file, journalLimit))
	if err != nil {
		return journal{}, fmt.Errorf("saved game lighting: %w", err)
	}
	var doc journalDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return journal{}, fmt.Errorf("saved game lighting: %w", err)
	}
	j := journal{confirmed: doc.Confirmed}
	if doc.Format != journalFormat || len(doc.Original) != len(j.original) || len(doc.Applied) != len(j.applied) {
		return journal{}, errors.New("saved game lighting has an unexpected format")
	}
	copy(j.original[:], doc.Original)
	copy(j.applied[:], doc.Applied)
	return j, errors.Join(j.original.Validate(), j.applied.Validate())
}

// Release ends the current game lighting without writing to the keyboard: the
// lighting used before the game is saved as a backup in path, and the watcher
// will not restore it. It calls setAside once that backup is safe, and lets the
// watcher go on if either fails. The caller must hold the keyboard open.
func Release(dir, path string, setAside func() error) error {
	entry, err := loadJournal(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return setAside()
	}
	if err != nil {
		return err
	}
	if err := engine.SaveBackup(path, entry.original); err != nil {
		return err
	}
	if err := setAside(); err != nil {
		return err
	}
	return removeJournal(dir)
}

func removeJournal(dir string) error {
	if err := os.Remove(filepath.Join(dir, journalName)); err != nil {
		return fmt.Errorf("saved game lighting: %w", err)
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
