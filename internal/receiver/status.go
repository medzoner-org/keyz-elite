package receiver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"keyz-elite-400/internal/keyz"
)

const (
	identityOp     = 0x05
	psd2           = "\x06\x00\x00\x00\x00\x40"
	identityWindow = 2 * time.Second
	profileWindow  = 5 * time.Second
	maxReports     = 64 // Including unrelated HID reports, per request.
)

var errUnrelatedReport = errors.New("unrelated HID report")

type transport interface {
	send(context.Context, Frame) error
	receive(context.Context) (Frame, error)
}

func identityQuery() Frame { return query(identityOp) }

func readStableProfile(ctx context.Context, device transport) (keyz.Profile, error) {
	var identity [1]Frame
	if err := exchange(ctx, device, identityQuery(), identity[:], identityWindow); err != nil {
		return keyz.Profile{}, fmt.Errorf("receiver identification: %w", err)
	}

	var first, second [frameCount]Frame
	if err := exchange(ctx, device, ProfileQuery(), first[:], profileWindow); err != nil {
		return keyz.Profile{}, fmt.Errorf("first receiver profile: %w", err)
	}
	// Do not send a second request if the first profile is invalid.
	if _, err := decodeProfile(first[:]); err != nil {
		return keyz.Profile{}, fmt.Errorf("first receiver profile: %w", err)
	}
	if err := exchange(ctx, device, ProfileQuery(), second[:], profileWindow); err != nil {
		return keyz.Profile{}, fmt.Errorf("second receiver profile: %w", err)
	}
	return StableProfile(first[:], second[:])
}

func exchange(ctx context.Context, device transport, request Frame, replies []Frame, window time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, window)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := device.send(ctx, request); err != nil {
		return err
	}
	index := 0
	for range maxReports {
		if err := ctx.Err(); err != nil {
			return err
		}
		reply, err := device.receive(ctx)
		if errors.Is(err, errUnrelatedReport) {
			continue
		}
		if err != nil {
			return err
		}
		if err := checkReply(request[1], reply, index); err != nil {
			return err
		}
		replies[index] = reply
		index++
		if index == len(replies) {
			return ctx.Err()
		}
	}
	return errors.New("receiver report limit reached")
}

func checkReply(opcode byte, reply Frame, index int) error {
	if opcode == profileOp {
		return checkProfileFrame(reply, index)
	}
	if reply[0] != reportID || reply[1] != identityOp || reply[2]&0x7f != 1 || reply[3] != 0 ||
		int(reply[4]&0xf) != len(psd2) || string(reply[5:5+len(psd2)]) != psd2 {
		return errors.New("receiver Psd2 signature not confirmed")
	}
	return nil
}
