package receiver

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"keyz-elite-400/internal/keyz"
)

func fragments(op byte, data []byte) []replyStep {
	count := (len(data) + payloadSize - 1) / payloadSize
	var steps []replyStep
	for part := range slices.Chunk(data, payloadSize) {
		frame := Frame{reportID, op, byte(count), byte(len(steps)), byte(len(part))}
		copy(frame[5:], part)
		steps = append(steps, replyStep{frame: frame})
	}
	return steps
}

func twice(op byte, first, second []byte) []exchangeStep {
	return []exchangeStep{{query(op), fragments(op, first)}, {query(op), fragments(op, second)}}
}

func diagnosisStart(linked byte) []exchangeStep {
	return []exchangeStep{
		{identityQuery(), fragments(identityOp, []byte(psd2))},
		{query(linkOp), fragments(linkOp, []byte{linked})},
	}
}

func TestDiagnoseReportsCompleteAndUnstableBlocks(t *testing.T) {
	profile := keyz.Profile{3: 3, 0x18: 4, 126: 0x5a, 127: 0xa5}
	keys := keyz.FactoryKeymap()
	keys[100*actionSize+3] ^= 1 // Beyond what the wired connection can read.
	colors := make([]byte, 378)
	changed := slices.Clone(colors)
	changed[0] = 1
	device := &scriptedTransport{t: t, quiet: true, pending: slices.Concat(diagnosisStart(1),
		twice(profileOp, profile[:], profile[:]),
		twice(keysOp, keys[:], keys[:]),
		twice(macrosOp, make([]byte, 252), make([]byte, 252)),
		twice(colorsOp, colors, changed),
		twice(powerOp, []byte{80, 1}, []byte{80, 1}),
	)}
	got, err := diagnose(t.Context(), device)
	if err != nil || len(device.pending) != 0 {
		t.Fatalf("incomplete diagnosis: %v", err)
	}
	want := []Block{
		{"profile", 128, []int{128, 128}, true, false, false}, {"keys", 512, []int{512, 512}, true, false, false},
		{"macros", 512, []int{252, 252}, true, false, false},
		{"colors", 378, []int{378, 378}, false, false, false}, {"power", 2, []int{2, 2}, true, false, false},
	}
	if !reflect.DeepEqual(got.Blocks, want) || !slices.Equal(got.ChangedSlots, []int{100}) || got.MacrosStored != nil {
		t.Fatalf("diagnosis %+v", got)
	}
	if *got.Power != (keyz.PowerSettings{SleepRaw: 4, SleepSeconds: 120, Debounce: 4}) || *got.Battery != (Battery{80, 1}) {
		t.Fatalf("power %+v, battery %+v", got.Power, got.Battery)
	}
}

func TestDiagnoseStopsAtFirstFailure(t *testing.T) {
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	wrongIndex := fragments(keysOp, make([]byte, 28))[1:]
	late := twice(profileOp, profile[:], profile[:])
	late[0].replies = append(late[0].replies, late[0].replies...)
	changedCount := fragments(profileOp, profile[:])
	changedCount[1].frame[2]++
	split := []replyStep{
		{frame: Frame{reportID, identityOp, 2, 0, 3, 6}},
		{frame: Frame{reportID, identityOp, 2, 1, 3, 0, 0, 0x40}},
	}
	oversized := fragments(profileOp, make([]byte, 142))
	for name, tt := range map[string]struct {
		steps  []exchangeStep
		blocks int
		text   string
	}{
		"asleep":         {diagnosisStart(0), 0, "asleep"},
		"fragment":       {slices.Concat(diagnosisStart(1), twice(profileOp, profile[:], profile[:]), []exchangeStep{{query(keysOp), wrongIndex}}), 1, "index 0"},
		"too much":       {slices.Concat(diagnosisStart(1), []exchangeStep{{query(profileOp), oversized}}), 0, "index 9"},
		"late reply":     {slices.Concat(diagnosisStart(1), late), 1, "late"},
		"count":          {slices.Concat(diagnosisStart(1), []exchangeStep{{query(profileOp), changedCount}}), 0, "index 1"},
		"split identity": {[]exchangeStep{{identityQuery(), split}}, 0, "Psd2"},
		"identified":     {[]exchangeStep{{identityQuery(), fragments(identityOp, []byte("\x06\x00\x00\x00\x00\xfd"))}}, 0, "Psd2"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := diagnose(t.Context(), &scriptedTransport{t: t, quiet: true, pending: tt.steps})
			if err == nil || !strings.Contains(err.Error(), tt.text) || len(got.Blocks) != tt.blocks {
				t.Fatalf("%+v, %v", got, err)
			}
		})
	}
	if _, err := diagnose(t.Context(), &scriptedTransport{t: t, quiet: true, pending: []exchangeStep{
		{identityQuery(), []replyStep{{err: context.DeadlineExceeded}}},
	}}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func noReply(ops ...byte) []exchangeStep {
	var steps []exchangeStep
	for _, op := range ops {
		steps = append(steps, exchangeStep{query(op), []replyStep{{err: context.DeadlineExceeded}}})
	}
	return steps
}

func TestDiagnoseContinuesAfterIncompleteReplies(t *testing.T) {
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	partial := append(fragments(keysOp, make([]byte, 512))[:18], replyStep{err: context.DeadlineExceeded})
	device := &scriptedTransport{t: t, quiet: true, pending: slices.Concat(diagnosisStart(1),
		twice(profileOp, profile[:], profile[:]), []exchangeStep{{query(keysOp), partial}},
		noReply(macrosOp, colorsOp), twice(powerOp, []byte{80, 1}, []byte{80, 1}))}
	got, err := diagnose(t.Context(), device)
	want := []Block{
		{"profile", 128, []int{128, 128}, true, false, false}, {"keys", 512, []int{252}, false, false, true},
		{"macros", 512, []int{0}, false, false, true}, {"colors", 378, []int{0}, false, false, true},
		{"power", 2, []int{2, 2}, true, false, false},
	}
	if !errors.Is(err, context.DeadlineExceeded) || !reflect.DeepEqual(got.Blocks, want) || got.ChangedSlots != nil || got.Battery == nil {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestOnlyReadRequestsAreAllowed(t *testing.T) {
	want := []byte{0x05, 0x07, 0x44, 0x41, 0x42, 0x43, 0x4a}
	for i, request := range readRequests {
		if request[1] != want[i] || request != query(want[i]) {
			t.Fatalf("unexpected request %x", request)
		}
	}
	// 0x06 resets the device; the others are the writes of the OEM driver.
	for _, op := range []byte{0x01, 0x02, 0x03, 0x04, 0x06, 0x09, 0x0a, 0x0b, 0x0f} {
		if slices.Contains(readRequests, query(op)) {
			t.Fatalf("write opcode %#x allowed", op)
		}
	}
}

func TestDiagnoseIgnoresNoticesAndMarksFlaggedReplies(t *testing.T) {
	notice := replyStep{frame: Frame{reportID, noticeOp, 1, 0, 1, 1}}
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	reads := twice(profileOp, profile[:], profile[:])
	reads[0].replies = slices.Concat([]replyStep{notice}, reads[0].replies, []replyStep{notice})
	reads[1].replies[2].frame[2] |= errorFlag
	device := &scriptedTransport{t: t, quiet: true, pending: slices.Concat(diagnosisStart(1), reads,
		noReply(keysOp, macrosOp, colorsOp, powerOp))}
	got, err := diagnose(t.Context(), device)
	want := Block{"profile", 128, []int{128, 128}, true, true, false}
	if !errors.Is(err, context.DeadlineExceeded) || !reflect.DeepEqual(got.Blocks[0], want) || got.Power != nil {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestDiagnoseIgnoresNoticeBeforeIdentity(t *testing.T) {
	steps := diagnosisStart(0)
	steps[0].replies = append([]replyStep{{frame: Frame{reportID, noticeOp, 1, 0, 1, 1}}}, steps[0].replies...)
	_, err := diagnose(t.Context(), &scriptedTransport{t: t, quiet: true, pending: steps})
	if err == nil || !strings.Contains(err.Error(), "asleep") {
		t.Fatalf("identity not accepted: %v", err)
	}
}

func TestQuietWindowChecksTheQueueAgain(t *testing.T) {
	stale := fragments(profileOp, []byte{1})
	device := &scriptedTransport{t: t, quiet: true, missed: true, replies: stale}
	if err := waitForQuiet(t.Context(), device); err == nil || !strings.Contains(err.Error(), "late") {
		t.Fatalf("stale reply accepted: %v", err)
	}
}

// noisyTransport adds a media report every millisecond, before each reply.
type noisyTransport struct {
	scriptedTransport
	noise int
}

func (n *noisyTransport) receive(ctx context.Context) (Frame, error) {
	if ctx.Err() != nil {
		return Frame{}, context.DeadlineExceeded
	}
	if n.noise++; len(n.replies) == 0 || n.noise%2 == 1 {
		time.Sleep(time.Millisecond)
		return Frame{}, errUnrelatedReport
	}
	return n.scriptedTransport.receive(ctx)
}

func TestDiagnoseToleratesContinuousMediaReports(t *testing.T) {
	keys := keyz.FactoryKeymap()
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	device := &noisyTransport{scriptedTransport: scriptedTransport{t: t, pending: slices.Concat(diagnosisStart(1),
		twice(profileOp, profile[:], profile[:]), twice(keysOp, keys[:], keys[:]),
		noReply(macrosOp, colorsOp, powerOp))}}
	got, err := diagnose(t.Context(), device)
	if !errors.Is(err, context.DeadlineExceeded) || !got.Blocks[1].Matching {
		t.Fatalf("%+v, %v", got, err)
	}
	if device.noise <= maxReports {
		t.Fatalf("only %d reports", device.noise)
	}
}

// brokenTransport times out while sending or while waiting for silence.
type brokenTransport struct {
	scriptedTransport
	sends     int
	failSend  int
	failQueue bool
}

func (b *brokenTransport) send(ctx context.Context, frame Frame) error {
	if b.sends++; b.sends == b.failSend {
		return context.DeadlineExceeded
	}
	return b.scriptedTransport.send(ctx, frame)
}

func (b *brokenTransport) queued() (bool, error) {
	if b.failQueue && b.sends == 2 {
		return false, context.DeadlineExceeded
	}
	return b.scriptedTransport.queued()
}

func TestDiagnoseStopsWhenTheRequestIsNotSent(t *testing.T) {
	for name, device := range map[string]*brokenTransport{
		"send":  {failSend: 3},
		"queue": {failQueue: true},
	} {
		t.Run(name, func(t *testing.T) {
			device.scriptedTransport = scriptedTransport{t: t, quiet: true, pending: diagnosisStart(1)}
			got, err := diagnose(t.Context(), device)
			if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errIncompleteReply) || len(got.Blocks) != 0 {
				t.Fatalf("%+v, %v", got, err)
			}
		})
	}
}

func TestDiagnoseRejectsStaleFragmentAfterTheNextRequest(t *testing.T) {
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	stale := fragments(keysOp, make([]byte, 14))
	device := &scriptedTransport{t: t, quiet: true, pending: slices.Concat(diagnosisStart(1),
		twice(profileOp, profile[:], profile[:]), noReply(keysOp), []exchangeStep{{query(macrosOp), stale}})}
	got, err := diagnose(t.Context(), device)
	if err == nil || !strings.Contains(err.Error(), "receiver macros: unexpected receiver fragment") || len(got.Blocks) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
}

// cancellingTransport cancels the caller while its last reply is being read.
type cancellingTransport struct {
	scriptedTransport
	cancel context.CancelFunc
}

func (c *cancellingTransport) receive(ctx context.Context) (Frame, error) {
	reply, err := c.scriptedTransport.receive(ctx)
	if err == nil && len(c.pending) == 0 && len(c.replies) == 0 {
		c.cancel()
	}
	return reply, err
}

func TestDiagnoseReportsCancellationDuringTheLastReply(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	profile := keyz.Profile{126: 0x5a, 127: 0xa5}
	device := &cancellingTransport{cancel: cancel, scriptedTransport: scriptedTransport{t: t, quiet: true, pending: slices.Concat(diagnosisStart(1),
		twice(profileOp, profile[:], profile[:]), noReply(keysOp, macrosOp, colorsOp), twice(powerOp, []byte{80, 1}, []byte{80, 1}))}}
	got, err := diagnose(ctx, device)
	last := got.Blocks[len(got.Blocks)-1]
	if !errors.Is(err, context.Canceled) || got.Battery != nil || last.Name != "power" || last.TimedOut || last.Matching {
		t.Fatalf("%+v, %v", got, err)
	}
}
