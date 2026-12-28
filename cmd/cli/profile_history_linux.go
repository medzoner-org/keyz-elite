package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"keyz-elite-400/internal/localprofile"
)

const historyUsage = "Usage: keyz profile history list DIR | save DIR PROFILE_JSON | restore DIR ID"

type localRevision struct {
	ID      string          `json:"id"`
	Profile json.RawMessage `json:"profile"`
}

func historyCommand(args []string, out io.Writer) error {
	if len(args) < 2 || !usablePath(args[1]) {
		return errors.New(historyUsage)
	}
	switch args[0] {
	case "list":
		if len(args) == 2 {
			return listHistory(out, args[1])
		}
	case "save":
		if len(args) == 3 && usablePath(args[2]) {
			return saveHistory(out, args[1], args[2])
		}
	case "restore":
		if len(args) == 3 {
			return restoreHistory(out, args[1], args[2])
		}
	}
	return errors.New(historyUsage)
}

func listHistory(out io.Writer, dir string) error {
	history, err := localprofile.NewHistory(dir)
	if err != nil {
		return err
	}
	revisions, err := history.List()
	if err != nil {
		return err
	}
	result := make([]localRevision, 0, len(revisions))
	for _, revision := range revisions {
		raw, err := revision.Profile.Export()
		if err != nil {
			return err
		}
		result = append(result, localRevision{ID: revision.ID.String(), Profile: raw})
	}
	return json.NewEncoder(out).Encode(result)
}

func saveHistory(out io.Writer, dir, path string) error {
	profile, err := importProfile(path)
	if err != nil {
		return err
	}
	history, err := localprofile.NewHistory(dir)
	if err != nil {
		return err
	}
	id, err := history.Append(profile)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, id)
	return err
}

func restoreHistory(out io.Writer, dir, rawID string) error {
	id, err := localprofile.ParseRevisionID(rawID)
	if err != nil {
		return err
	}
	history, err := localprofile.NewHistory(dir)
	if err != nil {
		return err
	}
	profile, err := history.Load(id)
	if err != nil {
		return err
	}
	return exportProfile(out, profile)
}
