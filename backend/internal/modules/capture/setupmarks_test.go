// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var setupCheckedAt = time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)

// memoryMarks stands in for the Redis store; failing makes every call fail.
type memoryMarks struct {
	at      map[string]time.Time
	ttl     time.Duration
	reads   int
	failing error
}

func (m *memoryMarks) Mark(_ context.Context, key string, at time.Time, ttl time.Duration) error {
	if m.failing != nil {
		return m.failing
	}
	m.at[key], m.ttl = at, ttl
	return nil
}

func (m *memoryMarks) LastOf(_ context.Context, keys []string) ([]time.Time, error) {
	m.reads++
	if m.failing != nil {
		return nil, m.failing
	}
	moments := make([]time.Time, len(keys))
	for i, key := range keys {
		moments[i] = m.at[key]
	}
	return moments, nil
}

func checksOver(marks *memoryMarks, log *bytes.Buffer) SetupChecks {
	return NewSetupChecks(func() SetupMarks { return marks }, func() time.Time { return setupCheckedAt },
		slog.New(slog.NewTextHandler(log, nil)))
}

func TestAMatchedVerificationIsAnsweredOnItsNumber(t *testing.T) {
	marks := &memoryMarks{at: map[string]time.Time{}}
	matched, other := ids.NewV7(), ids.NewV7()
	checks := checksOver(marks, &bytes.Buffer{})
	events := NewWhatsAppEventHandlers(&recordingWhatsAppReceiver{connection: matched}).WithSetupChecks(checks)
	if rec := serveWhatsApp(events, http.MethodGet, "/x?hub.challenge=c", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("the verification answered %d, want 200", rec.Code)
	}
	if marks.ttl != setupMarkTTL {
		t.Errorf("the mark lives %v, want %v", marks.ttl, setupMarkTTL)
	}
	h := ChannelHandlers{}.WithSetupChecks(checks)
	if got := h.wireWhatsAppConnection(t.Context(), WhatsAppConnection{ID: matched}).WebhookVerifiedAt; got == nil || !got.Equal(setupCheckedAt) {
		t.Errorf("the verified number answered webhookVerifiedAt %v, want %v", got, setupCheckedAt)
	}
	if got := h.wireWhatsAppConnection(t.Context(), WhatsAppConnection{ID: other}).WebhookVerifiedAt; got != nil {
		t.Errorf("another number answered webhookVerifiedAt %v, want none", got)
	}
}

func TestAListOfNumbersReadsTheirMarksOnce(t *testing.T) {
	verified, waiting := ids.NewV7(), ids.NewV7()
	marks := &memoryMarks{at: map[string]time.Time{whatsappVerifiedKey(verified): setupCheckedAt}}
	h := ChannelHandlers{}.WithSetupChecks(checksOver(marks, &bytes.Buffer{}))
	wired := h.wireWhatsAppConnections(t.Context(), []WhatsAppConnection{{ID: waiting}, {ID: verified}})
	if marks.reads != 1 {
		t.Errorf("a list of two numbers read the marks %d times, want once", marks.reads)
	}
	if wired[0].WebhookVerifiedAt != nil || wired[1].WebhookVerifiedAt == nil || !wired[1].WebhookVerifiedAt.Equal(setupCheckedAt) {
		t.Errorf("the list answered %v and %v, want none and %v", wired[0].WebhookVerifiedAt, wired[1].WebhookVerifiedAt, setupCheckedAt)
	}
}

func TestARefusedVerificationMarksNothing(t *testing.T) {
	marks := &memoryMarks{at: map[string]time.Time{}}
	receiver := &recordingWhatsAppReceiver{connection: ids.NewV7(), challengeErr: ErrWhatsAppEventRejected}
	events := NewWhatsAppEventHandlers(receiver).WithSetupChecks(checksOver(marks, &bytes.Buffer{}))
	if rec := serveWhatsApp(events, http.MethodGet, "/x?hub.challenge=c", "", ""); rec.Code != http.StatusForbidden || len(marks.at) != 0 {
		t.Errorf("a refused verification answered %d and left marks %v, want 403 and none", rec.Code, marks.at)
	}
}

func TestAStoreThatFailsLeavesTheVerificationAnsweredAndSaysSo(t *testing.T) {
	var log bytes.Buffer
	marks := &memoryMarks{failing: errors.New("redis down")}
	checks := checksOver(marks, &log)
	events := NewWhatsAppEventHandlers(&recordingWhatsAppReceiver{connection: ids.NewV7()}).WithSetupChecks(checks)
	if rec := serveWhatsApp(events, http.MethodGet, "/x?hub.challenge=c", "", ""); rec.Code != http.StatusOK || rec.Body.String() != "c" {
		t.Errorf("with the store down the verification answered %d %q, want 200 c", rec.Code, rec.Body.String())
	}
	if got := (ChannelHandlers{}).WithSetupChecks(checks).wireWhatsAppConnection(t.Context(), WhatsAppConnection{}).WebhookVerifiedAt; got != nil {
		t.Errorf("an unreadable mark answered %v, want none", got)
	}
	for _, want := range []string{"could not be recorded", "could not be read", "redis down"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log %q does not say %q", log.String(), want)
		}
	}
}

// stalledMarks never finishes a write until the test ends, as a Redis that
// stopped answering.
type stalledMarks struct {
	memoryMarks
	release chan struct{}
}

func (m *stalledMarks) Mark(context.Context, string, time.Time, time.Duration) error {
	<-m.release
	return nil
}

// heldContexts writes only once released, and reports whether its write
// context was still live then. It keeps the context a read came with.
type heldContexts struct {
	release   chan struct{}
	writeLive chan error
	read      context.Context
}

func (m *heldContexts) Mark(ctx context.Context, _ string, _ time.Time, _ time.Duration) error {
	<-m.release
	m.writeLive <- ctx.Err()
	return nil
}

func (m *heldContexts) LastOf(ctx context.Context, keys []string) ([]time.Time, error) {
	m.read = ctx
	return make([]time.Time, len(keys)), nil
}

// A mark goes on after the answer that stopped waiting for it. A read of the
// marks gives up rather than stall the page that asked.
func TestAMarkOutlivesItsAnswerAndAReadIsBounded(t *testing.T) {
	marks := &heldContexts{release: make(chan struct{}), writeLive: make(chan error, 1)}
	checks := NewSetupChecks(func() SetupMarks { return marks }, func() time.Time { return setupCheckedAt }, slog.New(slog.DiscardHandler))
	// A request out of time stands for one past setupMarkWait, without a real wait.
	answered, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	checks.mark(answered, zaloReachedKey)
	cancel()
	close(marks.release)
	if err := <-marks.writeLive; err != nil {
		t.Errorf("the write's context ended with the answer (%v), want it to go on", err)
	}
	checks.zaloReached(t.Context())
	if deadline, ok := marks.read.Deadline(); !ok || time.Until(deadline) > setupMarkWait {
		t.Errorf("the read's deadline is %v (set %t), want at most %v away", deadline, ok, setupMarkWait)
	}
}

func TestAStalledStoreDoesNotHoldTheZaloAnswer(t *testing.T) {
	marks := &stalledMarks{release: make(chan struct{})}
	t.Cleanup(func() { close(marks.release) })
	checks := NewSetupChecks(func() SetupMarks { return marks }, func() time.Time { return setupCheckedAt }, slog.New(slog.DiscardHandler))
	events := NewZaloEventHandlers(&rejectingZaloReceiver{}).WithSetupChecks(checks)
	// A request out of time stands for one past setupMarkWait, without a real wait.
	spent, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	rec := httptest.NewRecorder()
	events.ReceiveZaloOAWebhook(rec, httptest.NewRequestWithContext(spent, http.MethodPost, zaloWebhookPath, nil))
	if rec.Code != http.StatusOK {
		t.Errorf("with the store stalled the probe answered %d, want 200", rec.Code)
	}
}

// stalledReads never answers a read until the test ends, whatever its context
// says, as the bus client waits out a reply.
type stalledReads struct {
	memoryMarks
	release chan struct{}
}

func (m *stalledReads) LastOf(context.Context, []string) ([]time.Time, error) {
	<-m.release
	return nil, nil
}

func TestAReadThatIgnoresItsDeadlineStillGivesUp(t *testing.T) {
	marks := &stalledReads{release: make(chan struct{})}
	t.Cleanup(func() { close(marks.release) })
	checks := NewSetupChecks(func() SetupMarks { return marks }, func() time.Time { return setupCheckedAt }, slog.New(slog.DiscardHandler))
	// A request out of time stands for one past setupMarkWait, without a real wait.
	spent, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	if at, read := checks.zaloReached(spent); at != nil || read {
		t.Errorf("a read that never answered gave %v read=%t, want none read=false", at, read)
	}
}

func TestAnUnreadMarkIsToldApartFromNoMark(t *testing.T) {
	read := ChannelHandlers{}.WithSetupChecks(checksOver(&memoryMarks{at: map[string]time.Time{}}, &bytes.Buffer{}))
	if at, ok := read.setup.zaloReached(t.Context()); at != nil || !ok {
		t.Errorf("a store holding no mark answered %v read=%t, want none read=true", at, ok)
	}
	down := ChannelHandlers{}.WithSetupChecks(checksOver(&memoryMarks{failing: errors.New("redis down")}, &bytes.Buffer{}))
	if at, ok := down.setup.zaloReached(t.Context()); at != nil || ok {
		t.Errorf("a store that failed answered %v read=%t, want none read=false", at, ok)
	}
	if _, ok := (ChannelHandlers{}).setup.zaloReached(t.Context()); !ok {
		t.Error("a role without a store answered read=false, want its lack of marks read as none")
	}
}

func TestChecksMadeBeforeTheSlotIsFilledReadItsStore(t *testing.T) {
	var slot SetupMarkSlot
	checks := slot.Checks(slog.New(slog.DiscardHandler))
	slot.Use(&memoryMarks{at: map[string]time.Time{zaloReachedKey: setupCheckedAt}})
	if at, _ := (ChannelHandlers{}).WithSetupChecks(checks).setup.zaloReached(t.Context()); at == nil || !at.Equal(setupCheckedAt) {
		t.Errorf("checks made before Use answered %v, want the store's %v", at, setupCheckedAt)
	}
}

func TestARoleWithoutAStoreAnswersNoMoment(t *testing.T) {
	events := NewWhatsAppEventHandlers(&recordingWhatsAppReceiver{connection: ids.NewV7()})
	if rec := serveWhatsApp(events, http.MethodGet, "/x?hub.challenge=c", "", ""); rec.Code != http.StatusOK {
		t.Errorf("without a store the verification answered %d, want 200", rec.Code)
	}
	if got := (ChannelHandlers{}).wireWhatsAppConnection(t.Context(), WhatsAppConnection{}).WebhookVerifiedAt; got != nil {
		t.Errorf("without a store a number answered webhookVerifiedAt %v, want none", got)
	}
}

// zaloRegistrationSample is the unsigned message Zalo sends when the URL is saved.
const zaloRegistrationSample = `{"app_id":"1111222233334444","event_name":"user_send_text","timestamp":"1764070000123",` +
	`"sender":{"id":"5550001"},"recipient":{"id":"9990001"},"message":{"msg_id":"This is message id","text":"This is testing message"}}`

// acceptingZaloReceiver answers as the edge does for an event it skips.
type acceptingZaloReceiver struct{}

func (acceptingZaloReceiver) Receive(context.Context, []byte, string) (connectorsapi.ZaloWebhookReceipt, error) {
	return connectorsapi.ZaloWebhookReceipt{Skipped: 1}, nil
}

func TestOnlyZalosOwnChecksMarkTheWebhookReached(t *testing.T) {
	for _, test := range []struct {
		name      string
		receiver  ZaloEventReceiver
		body      string
		signature string
		reached   bool
	}{
		{name: "empty probe", receiver: &rejectingZaloReceiver{}, reached: true},
		{name: "registration sample", receiver: acceptingZaloReceiver{}, body: zaloRegistrationSample, reached: true},
		{name: "unsigned body the receiver skipped", receiver: acceptingZaloReceiver{}, body: `{"event_name":"user_send_text"}`},
		{name: "registration sample refused", receiver: &rejectingZaloReceiver{}, body: zaloRegistrationSample},
		{name: "unsigned event refused", receiver: &rejectingZaloReceiver{}, body: `{"event_name":"user_send_text"}`},
		{name: "signed event", receiver: acceptingZaloReceiver{}, body: `{"event_name":"user_send_text"}`, signature: "mac=1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			marks := &memoryMarks{at: map[string]time.Time{}}
			checks := checksOver(marks, &bytes.Buffer{})
			events := NewZaloEventHandlers(test.receiver).WithSetupChecks(checks)
			req := httptest.NewRequest(http.MethodPost, zaloWebhookPath, strings.NewReader(test.body))
			if test.signature != "" {
				req.Header.Set(zalo.SignatureHeader, test.signature)
			}
			events.ReceiveZaloOAWebhook(httptest.NewRecorder(), req)
			got, _ := ChannelHandlers{}.WithSetupChecks(checks).setup.zaloReached(t.Context())
			if (got != nil) != test.reached || (got != nil && !got.Equal(setupCheckedAt)) {
				t.Errorf("webhookReachedAt %v, want reached %t at %v", got, test.reached, setupCheckedAt)
			}
		})
	}
}
