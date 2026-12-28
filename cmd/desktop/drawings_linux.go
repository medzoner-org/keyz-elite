package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/keyz"
)

const (
	drawingHistoryName    = "per-key-drawings.json"
	drawingHistoryVersion = 1
	drawingHistoryLimit   = 20
	drawingHistoryBytes   = 128 << 10
)

type SentDrawing struct {
	SentAt  time.Time    `json:"sent_at"`
	Drawing keyz.Drawing `json:"drawing"`
}

type drawingHistory struct {
	Version int           `json:"version"`
	Sent    []SentDrawing `json:"sent"`
}

// recordDrawing runs before the write, since the colors cannot be read back.
func (k *Keyboard) recordDrawing(drawing keyz.Drawing) error {
	if err := k.saveDrawing(drawing); err != nil {
		slog.Warn("per-key drawing not saved; no write performed")
		return errDrawingNotSaved
	}
	return nil
}

func (k *Keyboard) saveDrawing(drawing keyz.Drawing) error {
	root, err := k.drawings()
	if err != nil {
		return err
	}
	defer root.Close()
	sent, err := readDrawings(root)
	if err != nil {
		return err
	}
	if len(sent) > 0 && sameDrawing(sent[0].Drawing, drawing) {
		return nil
	}
	latest := SentDrawing{SentAt: time.Now().UTC().Truncate(time.Second), Drawing: drawing}
	sent = append([]SentDrawing{latest}, sent[:min(len(sent), drawingHistoryLimit-1)]...)
	raw, err := json.Marshal(drawingHistory{Version: drawingHistoryVersion, Sent: sent})
	if err != nil {
		return err
	}
	return replacePrivate(root, drawingHistoryName, raw)
}

func (k *Keyboard) loadDrawings() ([]SentDrawing, error) {
	root, err := k.drawings()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readDrawings(root)
}

func sameDrawing(a, b keyz.Drawing) bool {
	return a.Background == b.Background && maps.Equal(a.Keys, b.Keys)
}

func readDrawings(root *os.Root) ([]SentDrawing, error) {
	raw, err := readPrivate(root, drawingHistoryName, drawingHistoryBytes)
	if errors.Is(err, os.ErrNotExist) {
		return []SentDrawing{}, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeDrawings(raw)
}

func readPrivate(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > limit {
		return nil, fmt.Errorf("%s must be a private file of at most %d bytes", name, limit)
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

func decodeDrawings(raw []byte) ([]SentDrawing, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var history drawingHistory
	if err := decoder.Decode(&history); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the drawing history")
	}
	if history.Version != drawingHistoryVersion || len(history.Sent) > drawingHistoryLimit {
		return nil, errors.New("unsupported drawing history")
	}
	for _, sent := range history.Sent {
		if _, err := sent.Drawing.Report(); err != nil {
			return nil, err
		}
	}
	return history.Sent, nil
}

// replacePrivate publishes a complete private file in place of target.
func replacePrivate(root *os.Root, target string, raw []byte) error {
	name := "." + target + "-" + rand.Text()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	if err := root.Rename(name, target); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
