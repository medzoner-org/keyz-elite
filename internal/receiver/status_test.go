package receiver

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"keyz-elite-400/internal/keyz"
)

type replyStep struct {
	frame Frame
	err   error
}

type exchangeStep struct {
	request Frame
	replies []replyStep
}

type scriptedTransport struct {
	t       *testing.T
	pending []exchangeStep
	replies []replyStep
	quiet   bool // Between requests, time out instead of failing the test.
	missed  bool // The first timeout hides a report which is already queued.
}

func (s *scriptedTransport) send(ctx context.Context, frame Frame) error {
	s.t.Helper()
	if len(s.replies) != 0 || len(s.pending) == 0 || frame != s.pending[0].request {
		s.t.Fatal("unexpected, repeated or out-of-sequence request")
	}
	if _, ok := ctx.Deadline(); !ok {
		s.t.Fatal("request without deadline")
	}
	s.replies = s.pending[0].replies
	s.pending = s.pending[1:]
	return nil
}

func (s *scriptedTransport) queued() (bool, error) { return len(s.replies) > 0, nil }

func (s *scriptedTransport) receive(ctx context.Context) (Frame, error) {
	s.t.Helper()
	if s.missed && len(s.replies) > 0 {
		s.missed = false
		return Frame{}, context.DeadlineExceeded
	}
	if len(s.replies) == 0 && s.quiet {
		return Frame{}, context.DeadlineExceeded
	}
	if len(s.replies) == 0 {
		s.t.Fatal("unexpected receive")
	}
	if _, ok := ctx.Deadline(); !ok {
		s.t.Fatal("receive without deadline")
	}
	reply := s.replies[0]
	s.replies = s.replies[1:]
	return reply.frame, reply.err
}

func TestReadStableProfile(t *testing.T) {
	profile := keyz.Profile{10: 1, 0x38: 0xff, 0x39: 0xff, 0x3a: 12, 126: 0x5a, 127: 0xa5}
	first := profileSteps(profile)
	profile[0x3a] = 16
	different := profileSteps(profile)
	profile[0x3a] = 12

	identityRequest := Frame{0: 0x13, 1: 0x05, 2: 1, 19: 0x19}
	profileRequest := Frame{0: 0x13, 1: 0x44, 2: 1, 19: 0x58}
	identity := Frame{0: 0x13, 1: 0x05, 2: 0x81, 3: 0, 4: 0x16, 5: 0x06, 10: 0x40}
	invalid := identity
	invalid[10] = 0xfd
	wrongOpcode := first[0].frame
	wrongOpcode[1] = 0xc4
	malformed := profileSteps(profile)
	malformed[9].frame[6] = 0
	flood := make([]replyStep, maxReports)
	for i := range flood {
		flood[i].err = errUnrelatedReport
	}

	for _, tt := range []struct {
		name     string
		steps    []exchangeStep
		wantErr  error
		wantText string
	}{
		{"stable", []exchangeStep{
			{identityRequest, []replyStep{{err: errUnrelatedReport}, {frame: identity}}},
			{profileRequest, first}, {profileRequest, first},
		}, nil, ""},
		{"wrong identity", []exchangeStep{{identityRequest, []replyStep{{frame: invalid}}}}, nil, "Psd2"},
		{"timeout", []exchangeStep{{identityRequest, []replyStep{{err: context.DeadlineExceeded}}}}, context.DeadlineExceeded, ""},
		{"disconnect", []exchangeStep{
			{identityRequest, []replyStep{{frame: identity}}},
			{profileRequest, []replyStep{first[0], {err: io.EOF}}},
		}, io.EOF, ""},
		{"unexpected reply", []exchangeStep{
			{identityRequest, []replyStep{{frame: identity}}},
			{profileRequest, []replyStep{{frame: wrongOpcode}}},
		}, nil, "unexpected receiver fragment"},
		{"bad first profile marker", []exchangeStep{
			{identityRequest, []replyStep{{frame: identity}}}, {profileRequest, malformed},
		}, nil, "profile marker missing"},
		{"different profile", []exchangeStep{
			{identityRequest, []replyStep{{frame: identity}}}, {profileRequest, first}, {profileRequest, different},
		}, nil, "changed between reads"},
		{"report limit", []exchangeStep{{identityRequest, flood}}, nil, "report limit reached"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			device := &scriptedTransport{t: t, pending: tt.steps}
			got, err := readStableProfile(t.Context(), device)
			if len(device.pending) != 0 || len(device.replies) != 0 {
				t.Fatal("expected exchange did not complete")
			}
			if tt.wantErr == nil && tt.wantText == "" {
				if err != nil || got != profile {
					t.Fatalf("stable profile not returned: %v", err)
				}
				return
			}
			if err == nil || got != (keyz.Profile{}) || !strings.Contains(err.Error(), tt.wantText) ||
				(tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("failure did not discard profile or returned wrong error: %v", err)
			}
		})
	}
}

func profileSteps(profile keyz.Profile) []replyStep {
	replies := make([]replyStep, frameCount)
	for i := range replies {
		offset := i * 14
		size := min(14, len(profile)-offset)
		frame := Frame{0x13, 0x44, 0x8a, byte(i), byte(size)}
		copy(frame[5:], profile[offset:offset+size])
		replies[i].frame = frame
	}
	return replies
}
