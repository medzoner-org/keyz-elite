package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"keyz-elite-400/internal/hidpolicy"
)

type hidDiagnostic string

const (
	hidDisabled    hidDiagnostic = "disabled"
	hidAbsent      hidDiagnostic = "absent"
	hidAmbiguous   hidDiagnostic = "ambiguous"
	hidDenied      hidDiagnostic = "permission-denied"
	hidCandidate   hidDiagnostic = "candidate"
	hidUnavailable hidDiagnostic = "unavailable"
)

type diagnosticReport struct {
	Session       string        `json:"session"`
	HID           hidDiagnostic `json:"hid"`
	WritesAllowed bool          `json:"writes_allowed_by_policy"`
}

func diagnose(ctx context.Context, out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	report := diagnosticReport{Session: sessionKind(os.Getenv("XDG_SESSION_TYPE")), HID: hidDisabled}
	if hidpolicy.Check(hidpolicy.Read) == nil {
		report.WritesAllowed = hidpolicy.Check(hidpolicy.Write) == nil
		report.HID = inspectHID()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(report)
}

func sessionKind(value string) string {
	switch value {
	case "wayland", "x11", "tty":
		return value
	default:
		return "unknown"
	}
}

// Inspect permissions without opening a device or querying its identity.
// The result is advisory: another process or a disconnect can change it.
func inspectHID() hidDiagnostic {
	paths, err := discover()
	switch {
	case err != nil:
		return hidUnavailable
	case len(paths) == 0:
		return hidAbsent
	case len(paths) != 1:
		return hidAmbiguous
	}
	err = unix.Faccessat(unix.AT_FDCWD, paths[0], unix.R_OK|unix.W_OK, unix.AT_EACCESS)
	switch {
	case err == nil:
		return hidCandidate
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		return hidDenied
	default:
		return hidUnavailable
	}
}
