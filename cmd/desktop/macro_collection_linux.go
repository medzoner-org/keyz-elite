package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"keyz-elite-400/internal/macrolibrary"
	"keyz-elite-400/internal/statedir"
)

const macroCollectionDir = "macro-collection-v1"

type MacroCollectionSnapshot struct {
	Revision  string   `json:"revision"`
	Documents []string `json:"documents"`
}

func (*InputPlanner) LoadMacroCollection() (MacroCollectionSnapshot, error) {
	root, err := desktopMacroRoot()
	if err != nil {
		return MacroCollectionSnapshot{}, err
	}
	defer root.Close()
	snapshot, err := macrolibrary.NewStoreAt(root, macroCollectionDir).Load()
	if err != nil {
		return MacroCollectionSnapshot{}, err
	}
	out := MacroCollectionSnapshot{Revision: formatMacroRevision(snapshot.Revision), Documents: make([]string, 0, len(snapshot.Macros))}
	for _, macro := range snapshot.Macros {
		document, err := encodeMacro(macro)
		if err != nil {
			return MacroCollectionSnapshot{}, err
		}
		out.Documents = append(out.Documents, document)
	}
	return out, nil
}

func (*InputPlanner) SaveMacroCollection(revision string, documents []string) (string, error) {
	base, err := parseMacroRevision(revision)
	if err != nil {
		return "", err
	}
	if documents == nil || len(documents) > macrolibrary.MaxMacros {
		return "", errors.New("invalid macro collection count")
	}
	macros := make([]macrolibrary.Macro, 0, len(documents))
	for i, document := range documents {
		macro, err := macrolibrary.Decode(strings.NewReader(document))
		if err != nil {
			return "", fmt.Errorf("macro %d: %w", i+1, err)
		}
		macros = append(macros, macro)
	}
	root, err := desktopMacroRoot()
	if err != nil {
		return "", err
	}
	defer root.Close()
	next, err := macrolibrary.NewStoreAt(root, macroCollectionDir).Save(base, macros)
	if err != nil {
		return "", err
	}
	return formatMacroRevision(next), nil
}

func desktopMacroRoot() (*os.Root, error) {
	root, err := stateRoot()
	if err != nil {
		return nil, err
	}
	if err := prepareMacroRoot(root); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func prepareMacroRoot(root *os.Root) error {
	if err := root.Mkdir(macroCollectionDir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// stateRoot opens the private state directory and checks that it is the one
// which was validated by path.
func stateRoot() (*os.Root, error) {
	dir, expected, err := statedir.Open()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	if err := checkOpenedState(root, expected); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return root, nil
}

func checkOpenedState(root *os.Root, expected os.FileInfo) error {
	actual, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(expected, actual) || !statedir.Private(actual) {
		return macrolibrary.ErrUnsafeStore
	}
	return nil
}

func formatMacroRevision(revision macrolibrary.Revision) string {
	if revision == (macrolibrary.Revision{}) {
		return ""
	}
	return hex.EncodeToString(revision[:])
}

func parseMacroRevision(value string) (macrolibrary.Revision, error) {
	var revision macrolibrary.Revision
	if value == "" {
		return revision, nil
	}
	if len(value) != hex.EncodedLen(len(revision)) {
		return revision, errors.New("invalid macro collection revision")
	}
	if _, err := hex.Decode(revision[:], []byte(value)); err != nil || revision == (macrolibrary.Revision{}) {
		return macrolibrary.Revision{}, errors.New("invalid macro collection revision")
	}
	return revision, nil
}
