package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"

	"keyz-elite-400/internal/evdevjournal"
	"keyz-elite-400/internal/evdevremap"
	"keyz-elite-400/internal/inputplan"
	"keyz-elite-400/internal/remap"
)

var readRemapRecovery = evdevremap.ReadRecoveryStatus
var readRemapPreflight = evdevremap.PreflightNodes

func remapPreflight(ctx context.Context, out io.Writer) error {
	nodes, err := readRemapPreflight(ctx)
	if errors.Is(err, evdevremap.ErrPair) {
		return errors.New("no unique KEYZ pair in sysfs; connect only one wired KEYZ")
	}
	if err != nil {
		return errors.New("KEYZ candidates could not be verified in sysfs")
	}
	return json.NewEncoder(out).Encode(struct {
		Status string                   `json:"status"`
		Nodes  [2]inputplan.InterfaceID `json:"candidate_nodes"`
	}{Status: "sysfs-only", Nodes: nodes})
}

type recoveryStatus string

const (
	noJournal            recoveryStatus = "no-journal"
	alreadyRestored      recoveryStatus = "already-restored"
	confirmationRequired recoveryStatus = "confirmation-required"
)

func remapRecoveryStatus(ctx context.Context, out io.Writer) error {
	path, err := evdevjournal.DefaultPath()
	if err != nil {
		return errors.New("remap recovery journal location unavailable")
	}
	entry, err := evdevjournal.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return encodeRecoveryStatus(out, noJournal)
	}
	if err != nil {
		return errors.New("remap recovery journal is unreadable or invalid; leave it untouched")
	}
	state, err := readRemapRecovery(ctx, entry)
	switch {
	case errors.Is(err, evdevremap.ErrInstance):
		return errors.New("remap recovery journal does not match this boot or keyboard instance; leave it untouched")
	case errors.Is(err, remap.ErrConflict):
		return errors.New("current keymap does not match the recovery journal; leave it untouched")
	case err != nil:
		return errors.New("remap recovery status could not be verified; leave the journal untouched")
	case state == remap.RecoveryAlreadyRestored:
		return encodeRecoveryStatus(out, alreadyRestored)
	case state == remap.RecoveryRequiresConfirmation:
		return encodeRecoveryStatus(out, confirmationRequired)
	default:
		return errors.New("invalid remap recovery status")
	}
}

func encodeRecoveryStatus(out io.Writer, state recoveryStatus) error {
	return json.NewEncoder(out).Encode(struct {
		Status recoveryStatus `json:"status"`
	}{state})
}
