package main

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"keyz-elite-400/internal/hidpolicy"
	"keyz-elite-400/internal/keyz"
	"keyz-elite-400/internal/receiver"
)

func TestReceiverStatusPolicy(t *testing.T) {
	stubDiscover(t) // The wired discovery path must never be reached.
	previous := readReceiverStatus
	t.Cleanup(func() { readReceiverStatus = previous })
	calls := 0
	readReceiverStatus = func(context.Context) (keyz.Status, error) {
		calls++
		return keyz.Status{Effect: 1, Name: "static", Brightness: 60}, nil
	}
	for _, mode := range []string{"off", "unknown", "read-only", "enabled"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(hidpolicy.Environment, mode)
			calls = 0
			var out bytes.Buffer
			if err := run(t.Context(), []string{"receiver-status", "backup.json"}, &out); err == nil || calls != 0 {
				t.Fatal("unexpected argument reached receiver")
			}
			err := run(t.Context(), []string{"receiver-status"}, &out)
			if mode == "off" || mode == "unknown" {
				if !errors.Is(err, hidpolicy.ErrDisabled) || calls != 0 || out.Len() != 0 {
					t.Fatalf("hardware gate was bypassed: %v", err)
				}
				return
			}
			if err != nil || calls != 1 || out.String() != "{\"effect\":1,\"name\":\"static\",\"brightness\":60}\n" {
				t.Fatalf("expected decoded receiver status: %v", err)
			}
		})
	}
}

func TestReceiverDiagnosePolicyAndPartialResult(t *testing.T) {
	stubDiscover(t)
	previous := diagnoseReceiver
	t.Cleanup(func() { diagnoseReceiver = previous })
	lost, calls := errors.New("link lost"), 0
	diagnoseReceiver = func(context.Context) (receiver.Diagnosis, error) {
		calls++
		return receiver.Diagnosis{Blocks: []receiver.Block{{Name: "profile", Expected: 128, Received: []int{128, 128}, Matching: true}}}, lost
	}
	var out bytes.Buffer
	t.Setenv(hidpolicy.Environment, "off")
	if err := run(t.Context(), []string{"receiver-diagnose"}, &out); !errors.Is(err, hidpolicy.ErrDisabled) || calls != 0 {
		t.Fatalf("hardware gate was bypassed: %v", err)
	}
	t.Setenv(hidpolicy.Environment, "read-only")
	want := `{"blocks":[{"name":"profile","expected_bytes":128,"received_bytes":[128,128],"matching":true,"flagged":false}]}` + "\n"
	if err := run(t.Context(), []string{"receiver-diagnose"}, &out); !errors.Is(err, lost) || calls != 1 || out.String() != want {
		t.Fatalf("%v, %q", err, out.String())
	}
}
