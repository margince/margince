// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The shared harness every dispatcher suite in this package rides —
// dispatcher_test.go (the gates that refuse), dispatcher_transmit_test.go (the
// policies that postpone and the message on the wire), and
// dispatcher_reason_test.go (what an attempt records).
//
// The dispatcher's collaborators are all true boundaries — the database, the
// provider's transport, the consent authority, the seat authority, the clock —
// so they are the only things faked here. Nothing asserts call ORDER against a
// mock; the one ordering invariant that matters (authority refuses before
// consent answers) is proven by observing whether the consent authority was
// consulted at all.

type fakeStore struct {
	payloadsCleared int
	payloadClearErr error
	delivery        Delivery
	loadErr         error
	// closedMeanwhile says a sender's cancel committed after the load.
	closedMeanwhile bool

	sent   string
	parked string
	failed string
	// parkedReceipt is the provider message id a park kept, empty on an ordinary
	// park. It is the difference between "this delivery stopped" and "this
	// delivery reached the customer and here is the provider's own id for it".
	parkedReceipt string
	// stamped is the RFC822 identity the receipt carried through to the store.
	// The dispatcher must hand the WHOLE receipt on: dropping this field on
	// the floor here is invisible until a sent message is filed under an
	// identity no reply will ever quote.
	stamped  string
	deferred string

	// marked and cleared count the at-most-once marker's two transitions. They
	// are COUNTS rather than flags because the invariant is about how many times
	// each happened relative to the provider call: one mark before a
	// transmission, and a retraction only on a definite answer.
	marked  int
	cleared int
	// handedOver is the handover marker as the row holds it. A sender's cancel
	// is admitted only while it is false.
	handedOver bool

	// Per-transition faults. ErrTerminal from any of them is the benign
	// no-op the store documents: a newer attempt already closed the row.
	sentErr   error
	parkErr   error
	failedErr error
	deferErr  error
	markErr   error
	clearErr  error
}

func (f *fakeStore) Load(context.Context, ids.UUID) (Delivery, error) { return f.delivery, f.loadErr }

func (f *fakeStore) RecordSent(_ context.Context, _ ids.UUID, receipt connector.SendReceipt) error {
	f.sent = receipt.ProviderMessageID
	f.stamped = receipt.RFC822MessageID
	return f.sentErr
}

func (f *fakeStore) Park(_ context.Context, _ ids.UUID, r string) error {
	f.parked = r
	return f.parkErr
}

// ParkTransmitted shares parkErr with Park — both are the same guarded
// transition to 'parked' — but records the receipt it kept SEPARATELY, because
// that is the fact this park exists for: a message the provider accepted, whose
// id would otherwise be the only thing lost.
func (f *fakeStore) ParkTransmitted(_ context.Context, _ ids.UUID, reason, providerMessageID string) error {
	f.parked = reason
	f.parkedReceipt = providerMessageID
	return f.parkErr
}

func (f *fakeStore) RecordFailure(_ context.Context, _ ids.UUID, r string) error {
	f.failed = r
	return f.failedErr
}

// RecordDeferral is a DISTINCT transition, not an alias of RecordFailure: it
// also gives back the attempt Load counted. Recording it separately here is
// what lets a test prove the dispatcher took the deferral path rather than
// noting a failure that would quietly spend a rung of the transmit ladder.
func (f *fakeStore) RecordDeferral(_ context.Context, _ ids.UUID, r string) error {
	f.deferred = r
	if f.deferErr == nil {
		f.delivery.Attempts = max(f.delivery.Attempts-1, 0)
	}
	return f.deferErr
}

// MarkInFlight records the pre-call marker the fake delivery ALSO carries
// forward, so a second dispatch of the same fake store sees what the first one
// wrote. Without that the crash case could not be exercised at all: the whole
// guarantee is that the marker outlives the attempt that set it.
func (f *fakeStore) MarkInFlight(_ context.Context, _ ids.UUID) error {
	if f.markErr != nil {
		return f.markErr
	}
	f.marked++
	at := testNow
	f.delivery.InFlightAt = &at
	f.handedOver = true
	return nil
}

// MarkHandover shares markErr with MarkInFlight: both are the one write the
// dispatcher commits before the wire.
func (f *fakeStore) MarkHandover(_ context.Context, _ ids.UUID) error {
	if f.markErr != nil {
		return f.markErr
	}
	f.handedOver = true
	return nil
}

func (f *fakeStore) ClearHandover(_ context.Context, _ ids.UUID) error {
	f.handedOver = false
	return nil
}

// StillPending answers for a delivery the test did or did not close after its load.
func (f *fakeStore) StillPending(_ context.Context, _ ids.UUID) (bool, error) {
	return !f.closedMeanwhile, nil
}

// ClearPayloadRef records that the one-time link material was retired, so a
// test can assert the dispatcher retires it on exactly the terminal outcomes.
func (f *fakeStore) ClearPayloadRef(_ context.Context, _ ids.UUID) error {
	if f.payloadClearErr != nil {
		return f.payloadClearErr
	}
	f.payloadsCleared++
	f.delivery.PayloadRef = ""
	return nil
}

func (f *fakeStore) ClearInFlight(_ context.Context, _ ids.UUID) error {
	if f.clearErr != nil {
		return f.clearErr
	}
	f.cleared++
	f.delivery.InFlightAt = nil
	return nil
}

type fakeSender struct {
	calls int
	seen  connector.EmailMessage
	err   error
}

func (f *fakeSender) SendEmail(_ context.Context, _ connector.Auth, m connector.EmailMessage) (connector.SendReceipt, error) {
	f.calls++
	f.seen = m
	return connector.SendReceipt{ProviderMessageID: "gmsg1", RFC822MessageID: "stamped@mail.gmail.com"}, f.err
}

// carryingSender is fakeSender that declares it can transmit files, which is
// what lets a case reach the integrity gate: the carriage gate refuses first on
// a channel that cannot carry them at all, and would mask every case about the
// files themselves.
type carryingSender struct {
	fakeSender
}

func (c *carryingSender) Carriage() connector.Carriage {
	return connector.Carriage{Carries: true, MaxFiles: 10, MaxBytesPerFile: 25 << 20}
}

var _ connector.AttachmentCarrier = (*carryingSender)(nil)

// stubMessageSender is the CHANNEL provider boundary for the cases that run
// against the fake store. It is spelled apart from fakeSender because the two
// seams differ in the one way these cases are about: nothing at this provider
// can be asked afterwards whether a message already went.
type stubMessageSender struct {
	calls int
	err   error
}

func (s *stubMessageSender) SendMessage(context.Context, connector.Auth, connector.ChannelMessage) (connector.SendReceipt, error) {
	s.calls++
	return connector.SendReceipt{ProviderMessageID: channelReceiptID}, s.err
}

// channelReceiptID is what the stub provider hands back — Telegram's own
// message id, the value a park after a failed receipt has to keep.
const channelReceiptID = "9911"

type fakeResolver struct {
	sender  connector.EmailSender
	channel connector.MessageSender
	granted []string
	err     error
}

func (f fakeResolver) Resolve(context.Context, ids.UserID, string, *ids.UUID) (connector.EmailSender, connector.Auth, []string, error) {
	return f.sender, connector.Auth("cred"), f.granted, f.err
}

// ResolveChannel answers with the bot token itself as the credential, which is
// what the real resolver hands back: a channel binding has no OAuth bundle and
// therefore no scope list either.
func (f fakeResolver) ResolveChannel(context.Context, ids.UserID, string) (connector.MessageSender, connector.Auth, error) {
	return f.channel, connector.Auth("bot-token"), f.err
}

// stubConsent records WHO it was asked about, not only what it answered. The
// recipient list is the gate's whole subject: a gate handed the wrong
// addressees answers correctly about the wrong contacts, which is
// indistinguishable from a pass unless the argument itself is asserted.
//
// It records each recipient's own LABEL — the address for mail, provider:account
// for a channel — because that is the fact every case here asserts, and because
// a stub that flattened a channel recipient to its empty Email field would let a
// delivery reach the gate naming nobody and still read as asked-about.
type stubConsent struct {
	err   error
	asked []string
	// ticket is what AuthorizeTransmit hands back. The zero value is a
	// DELIBERATE default of "no decision recorded", so a test that forgets to
	// arm it sees transmit refuse rather than silently sending — the harness
	// arms a current ticket in armTicket below.
	ticket commsauthz.TransmitTicket
	// armed says the test set ticket deliberately, including to a zero-valued
	// one. Without it a test pinning "no decision was recorded" is
	// indistinguishable from a test that armed nothing.
	armed     bool
	authzErr  error
	authzSeen int
	// authzAsked is who the ENGINE was put to, recorded the same way asked
	// records the legacy gate's list. The dispatcher asks only the engine now,
	// so this is the field a coverage case asserts on.
	authzAsked []string
	// recheck is what RecheckTransmit hands back; nil keeps the issued ticket.
	recheck    *commsauthz.TransmitTicket
	permitBusy bool
	readyErr   error
	lastPermit *testTransmitPermit
}

// RecheckTransmit stands in for the second look at the wire.
func (s *stubConsent) RecheckTransmit(_ context.Context, _ commsauthz.TransmitRequest, issued commsauthz.TransmitTicket) (commsauthz.TransmitTicket, error) {
	if s.recheck != nil {
		return *s.recheck, nil
	}
	return issued, nil
}

// RequireGrantedForRecipients satisfies the seam. The DISPATCHER no longer calls
// it — the engine is the only authority at transmit — so a case arming s.err
// proves nothing about what stops a send. It records what it was asked so a
// case can assert the dispatcher does NOT ask it.
func (s *stubConsent) RequireGrantedForRecipients(_ context.Context, recipients []connector.Recipient, _ string) error {
	s.asked = nil
	for _, r := range recipients {
		if r.Channel != nil {
			s.asked = append(s.asked, r.Channel.Provider+":"+r.Channel.ChannelUserID)
			continue
		}
		s.asked = append(s.asked, r.Email)
	}
	return s.err
}

// stubSeats answers the live-seat gate. The zero value is a deactivated
// sender, so a test that means "still employed" has to say so.
type stubSeats struct {
	active bool
	reason string
	err    error
}

func (s stubSeats) ActiveSeat(context.Context, ids.UserID) (bool, string, error) {
	return s.active, s.reason, s.err
}

// liveSeat is the ordinary case every test that is not ABOUT the seat gate
// wants: the sender is still a permitted human.
func liveSeat() stubSeats { return stubSeats{active: true} }

const sendScope = "https://www.googleapis.com/auth/gmail.send"

var testNow = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// testMaxAttempts stands in for the ladder length compose reads off River's
// job configuration; the exhaustion test pins a delivery against it.
const testMaxAttempts = 5

func liveDelivery() Delivery {
	return Delivery{
		ID: ids.NewV7(), UserID: ids.New[ids.UserKind](), Provider: "gmail",
		MessageID: "abc@margince.test", Recipients: []string{"buyer@example.com"},
		Cc: []string{"cc@example.com"}, ConsentPurpose: "marketing",
		Subject: "Re: pricing", Body: "As discussed.",
		InReplyTo: "anchor@example.com", References: []string{"anchor@example.com"},
		ListUnsubscribe: "<https://margince.test/u/tok>",
		Status:          StatusPending, Attempts: 1, CreatedAt: testNow.Add(-time.Minute),
	}
}

// channelDelivery is liveDelivery's channel-shaped twin: the same staged
// message on the transport whose retries cannot detect a prior send. The mail
// fields are absent rather than zeroed by accident — a channel message has no
// subject, no address list and no RFC822 identity — and ChannelUserID being
// non-nil is what the dispatcher reads as the row's shape.
func channelDelivery() Delivery {
	recipient := "778899"
	return Delivery{
		ID: ids.NewV7(), UserID: ids.New[ids.UserKind](), Provider: "telegram",
		ChannelUserID: &recipient, ConsentPurpose: "transactional",
		Body: "On its way today.", InReplyTo: "4231",
		Status: StatusPending, Attempts: 1, CreatedAt: testNow.Add(-time.Minute),
	}
}

func newTestDispatcher(store deliveryStore, res ConnectionResolver, consent ConsentGate, policies ...SendPolicy) *Dispatcher {
	return newSeatedDispatcher(store, res, liveSeat(), consent, policies...)
}

// newSeatedDispatcher is newTestDispatcher with the seat authority spelled
// out, for the cases that are about the seat rather than about what comes
// after it.
func newSeatedDispatcher(store deliveryStore, res ConnectionResolver, seats SeatAuthority, consent ConsentGate, policies ...SendPolicy) *Dispatcher {
	// A nil attachment authority is the fail-closed default, and it is inert
	// for every delivery here: the integrity gate only asks when a delivery
	// actually carries files, and these carry none. A case about attachments
	// uses newAttachmentDispatcher and passes its own stub.
	return NewDispatcher(store, res, seats, nil, consent, policies, func() time.Time { return testNow }, time.Hour, testMaxAttempts)
}

// newAttachmentDispatcher is newSeatedDispatcher with the attachment authority
// under test wired, and a live seat, so a case can assert on the integrity gate
// without restating the rest of the chain.
func newAttachmentDispatcher(store deliveryStore, res ConnectionResolver, files AttachmentAuthority) *Dispatcher {
	return NewDispatcher(store, res, stubSeats{active: true}, files, &stubConsent{}, nil,
		func() time.Time { return testNow }, time.Hour, testMaxAttempts)
}

// stubAttachments is a scripted AttachmentAuthority: it records what it was
// asked about, so a case can prove the gate asked at all.
type stubAttachments struct {
	ok     bool
	reason string
	err    error
	asked  []ids.UUID
	// read records what the transmit actually opened, and readErr fails that
	// read after the gate has passed — the window a scan or an outage lands in.
	read    []ids.UUID
	readErr error
}

func (s *stubAttachments) EnsureTransmittable(_ context.Context, _ ids.UserID, attachmentIDs []ids.UUID) (bool, string, error) {
	s.asked = append(s.asked, attachmentIDs...)
	return s.ok, s.reason, s.err
}

// ReadForSend answers with one body per id, naming the file it came from so a
// test asserting on what reached the wire can tell them apart. readErr is how a
// case makes the object store fail after the gate has already passed.
func (s *stubAttachments) ReadForSend(_ context.Context, _ ids.UserID, attachmentIDs []ids.UUID) ([][]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	s.read = append(s.read, attachmentIDs...)
	out := make([][]byte, 0, len(attachmentIDs))
	for _, id := range attachmentIDs {
		out = append(out, []byte("bytes-of-"+id.String()))
	}
	return out, nil
}

// dispatch runs one attempt and drops the postponement interval, which most
// cases here do not assert on. A case about the interval calls
// DispatchWithWait directly — the production caller always does, because a
// postponement the caller does not honor comes back on its own schedule
// rather than the one the policy asked for.
func dispatch(ctx context.Context, d *Dispatcher, id ids.UUID) (Outcome, error) {
	outcome, _, err := d.DispatchWithWait(ctx, id)
	return outcome, err
}

type consentFunc func(context.Context, []connector.Recipient, string) error

// AuthorizeTransmit hands back a ticket covering exactly the attempt it was
// asked about, so a test using this shorthand double is testing the gate it
// named and not the ticket check beside it.
func (f consentFunc) AuthorizeTransmit(_ context.Context, req commsauthz.TransmitRequest) (commsauthz.TransmitTicket, error) {
	return commsauthz.TransmitTicket{
		DeliveryID:    req.DeliveryID,
		Attempt:       req.Attempt,
		DecisionSetID: ids.NewV7(),
		Allowed:       true,
	}, nil
}

// RecheckTransmit keeps the issued ticket: this double answers the same both times.
func (f consentFunc) RecheckTransmit(_ context.Context, _ commsauthz.TransmitRequest, issued commsauthz.TransmitTicket) (commsauthz.TransmitTicket, error) {
	return issued, nil
}

func (f consentFunc) RequireGrantedForRecipients(ctx context.Context, r []connector.Recipient, p string) error {
	return f(ctx, r, p)
}

// AuthorizeTransmit stands in for the engine. It returns whatever the test
// armed, so a test can pin the two cases that matter here: a ticket for the
// wrong attempt, and no ticket at all.
func (s *stubConsent) AuthorizeTransmit(_ context.Context, req commsauthz.TransmitRequest) (commsauthz.TransmitTicket, error) {
	s.authzSeen++
	s.authzAsked = nil
	for _, r := range req.Recipients {
		if r.Channel != nil {
			s.authzAsked = append(s.authzAsked, r.Channel.Provider+":"+r.Channel.ChannelUserID)
			continue
		}
		s.authzAsked = append(s.authzAsked, r.Email)
	}
	if s.authzErr != nil {
		return commsauthz.TransmitTicket{}, s.authzErr
	}
	if s.armed {
		return s.ticket, nil
	}
	// Unarmed, the stub permits: a case that is about seats, attachments or
	// scopes says nothing about consent and should not have to arm it. It must
	// NOT mirror s.err — that field is the LEGACY gate's answer, which the
	// dispatcher no longer consults, and a stub that refused here too would
	// make a case pass for a reason it never stated.
	return commsauthz.TransmitTicket{
		DeliveryID:    req.DeliveryID,
		Attempt:       req.Attempt,
		DecisionSetID: ids.NewV7(),
		Allowed:       true,
	}, nil
}

type testTransmitPermit struct {
	ticket   commsauthz.TransmitTicket
	readyErr error
	closed   bool
}

func (p *testTransmitPermit) Ticket() commsauthz.TransmitTicket { return p.ticket }
func (p *testTransmitPermit) Ready(ctx context.Context) error {
	if p.readyErr != nil {
		return p.readyErr
	}
	return ctx.Err()
}
func (p *testTransmitPermit) Close(context.Context) { p.closed = true }

func (s *stubConsent) AcquireTransmitPermit(ctx context.Context, req commsauthz.TransmitRequest, issued commsauthz.TransmitTicket) (commsauthz.TransmitPermit, error) {
	if s.permitBusy {
		return nil, nil //nolint:nilnil // Exercise the permit contract for busy capacity.
	}
	fresh, err := s.RecheckTransmit(ctx, req, issued)
	if err != nil {
		return nil, err
	}
	s.lastPermit = &testTransmitPermit{ticket: fresh, readyErr: s.readyErr}
	return s.lastPermit, nil
}

func (f consentFunc) AcquireTransmitPermit(ctx context.Context, req commsauthz.TransmitRequest, issued commsauthz.TransmitTicket) (commsauthz.TransmitPermit, error) {
	fresh, err := f.RecheckTransmit(ctx, req, issued)
	if err != nil {
		return nil, err
	}
	return &testTransmitPermit{ticket: fresh}, nil
}
