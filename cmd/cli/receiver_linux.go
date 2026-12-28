package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"keyz-elite-400/internal/receiver"
)

var (
	readReceiverStatus = receiver.ReadStatus
	diagnoseReceiver   = receiver.Diagnose
)

func receiverDiagnose(ctx context.Context, out io.Writer) error {
	diagnosis, err := diagnoseReceiver(ctx)
	if len(diagnosis.Blocks) == 0 {
		return err
	}
	return errors.Join(err, json.NewEncoder(out).Encode(diagnosis))
}

func receiverStatus(ctx context.Context, out io.Writer) error {
	status, err := readReceiverStatus(ctx)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(status)
}
