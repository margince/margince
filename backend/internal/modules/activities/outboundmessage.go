// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// One send's derived facts, and the two rows they become.
//
// Apart from the send decision itself because they answer a different question:
// SendEmail decides WHETHER a message may go, and this decides what the
// timeline and the delivery each receive once it may. The split matters most
// where the two rows deliberately DIFFER — the wire body carries a live
// unsubscribe token and the recorded one carries a redacted copy, and having
// both projections in one place is what keeps that difference deliberate.

import (
	"strings"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/credentialmask"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryrepeat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// outboundMessage is one send's derived facts, computed before the
// transaction opens so the transaction holds writes only. The timeline row and
// the delivery are two renderings of THIS value, which is why they are built
// side by side: a field that disagreed between them would be a message whose
// record and whose transmission say different things.
type outboundMessage struct {
	in        SendEmailInput
	messageID string
	// body is what the recipient receives; recordedBody is what the
	// workspace keeps. They differ by exactly one thing — the live
	// preference token the footer carries — because the timeline row is
	// served back to any seat holding activity:read, and that token is a
	// bearer credential over the recipient's consent record (see
	// redactedToken). Only the delivery may read body.
	body         string
	recordedBody string
	// htmlBody is the markup alternative, empty for a plain-text send. It
	// carries the SAME sign-off and the same unsubscribe footer as body: two
	// alternatives of one message that disagreed would be two messages, and the
	// recipient's client decides which one they read.
	htmlBody string
	// inlineLogoKey is the stored logo htmlBody embeds, empty when none.
	inlineLogoKey string
	// fromName is who the recipient sees this is from. Resolved at send time
	// from the authenticated sender rather than at transmit, so a rename
	// between attempts cannot change a message already in flight.
	fromName string
	// files is what this message carries, already snapshotted.
	files           []OutboundFile
	listUnsubscribe string
	// advertising says the body carries the advertising duties: the
	// marketing-only disclosures and the unsubscribe surface.
	advertising bool
	to          []string
	links       []ActivityLinkInput
	// provider is the mailbox this send goes out through, resolved once per
	// send. It names the DELIVERY only: the timeline row's natural key is the
	// transport-independent mail identity (connector.EmailSourceSystem), so the
	// provider's echo collapses onto this row whichever connector reads it back
	// — including a colleague's IMAP when we sent over Gmail, which used to be
	// a second timeline row nothing could fold.
	provider string
	// connection is the sender's mailbox of provider the send goes out from.
	connection ids.UUID
	// authored says how much of body and htmlBody the author wrote.
	authored authorship
}

// authorship is what a delivery keeps so a send can repeat it. It holds the
// part of the wire text the author wrote and what the send stated about why.
type authorship struct {
	body, html string
	claims     []byte
}

// redactedMeetingLink stands in for a guest's management link in the copy the
// workspace records. The link alone cancels or moves the host's meeting
// through the public door. The row is served to every seat that may read mail.
const redactedMeetingLink = "meeting-link-redacted"

// withholdingFromRecord keeps secret in the delivery and out of the timeline
// row, the way the footer's preference token is kept.
func (p PreparedSend) withholdingFromRecord(secret string) PreparedSend {
	if secret != "" {
		p.message.recordedBody = strings.ReplaceAll(p.message.recordedBody, secret, redactedMeetingLink)
	}
	return p
}

// htmlAlternativeNote marks a timeline row whose message also went out as
// markup. A fixed sentence rather than the markup itself: the row is served to
// every seat holding activity:read and rendering a sender's HTML there would
// put caller-supplied markup into our own document.
var htmlAlternativeNote = systemtext.Literal("activity.html_alternative")

// activity is the timeline row the send commits.
func (m outboundMessage) activity(chain threading) LogActivityInput {
	// The mail identity, not the sending provider: this row and every captured
	// copy of the same message must land on ONE key or the echo forks the
	// timeline (connector.EmailSourceSystem says why).
	direction, sourceSystem := "outbound", connector.EmailSourceSystem
	recorded := m.recordedBody
	if m.htmlBody != "" {
		// The timeline keeps the PLAIN alternative, and says so when a markup
		// one also went out.
		//
		// The two parts are supplied independently by the caller, so nothing
		// makes them say the same thing — a recipient whose client renders
		// markup can read something the plain part never mentioned. Every
		// activity:read on this row would otherwise show only the benign half
		// and give no sign the other exists, which is worse than showing markup
		// nobody can read: it is a record that looks complete.
		recorded += "\n\n[" + htmlAlternativeNote + "]"
	}
	return SentRecord(LogActivityInput{
		correspondenceEntity: m.in.SendingEntity,
		statedCountries:      m.statedCountries(),
		SystemText:           outboundMessageText(m.recordedBody, m.htmlBody != ""),
		Kind:                 "email",
		Subject:              &m.in.Subject,
		Body:                 &recorded,
		Direction:            &direction,
		Links:                m.links,
		continues:            chain.continues,
		Source:               sourceManual,
		SourceSystem:         &sourceSystem,
		SourceID:             &m.messageID,
		ThreadKey:            chain.threadKey,
		// This row IS the sent copy — its natural key is the one the provider's
		// echo carries, so the echo's upsert will find it and write nothing.
		// The correspondence evidence the echo used to bring therefore has to
		// be written here or it is never written at all (ADR-0072 §1: an
		// outbound activity to an address is what makes it
		// correspondence-positive).
		CounterpartyEmail:            primaryCounterparty(m.to, m.in.Recipients),
		CounterpartyOutboundAttested: true,
	})
}

// SentRecord is the timeline row a send stores. Its subject and body are masked
// by the rules capture uses for every copy it reads. The row is served to every
// seat that may read the mail. The provider's echo then joins a row that already
// reads as a captured copy. Every send builds its row here, and the delivery
// keeps the text as typed.
func SentRecord(in LogActivityInput) LogActivityInput {
	in.Subject = maskedText(in.Subject)
	in.Body = maskedText(in.Body)
	return in
}

func maskedText(text *string) *string {
	if text == nil {
		return nil
	}
	masked := credentialmask.MaskText(*text)
	return &masked
}

// delivery is the same message as the delivery machinery receives it.
func (m outboundMessage) delivery(activityID ids.UUID, chain threading, origin SendOrigin) DeliveryRequest {
	return DeliveryRequest{
		ActivityID:     ids.From[ids.ActivityKind](activityID),
		Provider:       m.provider,
		ConnectionID:   m.connection,
		MessageID:      m.messageID,
		Recipients:     m.to,
		Cc:             m.in.Cc,
		Bcc:            m.in.Bcc,
		Subject:        m.in.Subject,
		Body:           m.body,
		HTMLBody:       m.htmlBody,
		InlineLogoKey:  m.inlineLogoKey,
		FromName:       m.fromName,
		Attachments:    m.files,
		ConsentPurpose: m.in.ConsentPurpose,
		Authorization:  m.authorization(origin),
		// Carried through rather than re-derived: only the caller that claimed
		// the held row knows which one it claimed.
		ResumingIntentID: m.in.ResumingIntentID,
		// The author's own text, beside the rendered text above. See the
		// fields on SendEmailInput for why a decision is compared against this
		// one rather than against what goes on the wire.
		AuthoredSubject: m.in.Subject,
		AuthoredBody:    m.in.Body,
		AuthoredHTML:    m.in.HTMLBody,
		InReplyTo:       chain.inReplyTo,
		References:      chain.references,
		ThreadKey:       chain.threadKey,
		SplitFromThread: chain.splitFrom,
		AnswersActivity: chain.answers,
		ListUnsubscribe: m.listUnsubscribe,
		Repeat: deliveryrepeat.Repeat{
			BodyLen: utf8.RuneCountInString(m.authored.body), HTMLLen: utf8.RuneCountInString(m.authored.html),
			Claims: m.authored.claims, From: m.in.ResentFrom,
		},
	}
}

// authorization is the question the engine is asked about this message.
//
// Built here because this is where the whole message is known — the merged
// recipient list including blind copies, the content that will actually go out,
// and the purpose the caller named. A stager that rebuilt it would be reading
// the same message a second time, and the two readings would drift.
//
// Recipients is the MERGED list, not the To: line. A blind copy is blind to the
// other recipients and never to the engine.
func (m outboundMessage) authorization(origin SendOrigin) commsauthz.Request {
	return commsauthz.Request{
		Recipients:       connector.EmailRecipients(m.in.Recipients),
		Context:          m.in.Context,
		LegacyPurposeKey: m.in.ConsentPurpose,
		MarketingPurpose: m.in.MarketingPurpose,
		OperatorReason:   m.in.OperatorReason,
		Evidence:         m.evidence(origin),
		// The anchor is where a reply's own answer comes from: a message
		// continuing a thread the subject started is a reply whether or not the
		// caller thought to say so. Zero on an account-started send, which is
		// exactly what tells the engine there is no thread to lean on.
		AnchorActivityID:  origin.anchor.UUID,
		Links:             linkedRecordIDs(m.links),
		Subject:           m.in.Subject,
		Body:              m.body,
		AuthoredSubject:   m.in.Subject,
		AuthoredBody:      m.in.Body,
		AuthoredHTML:      m.in.HTMLBody,
		AuthoredFileNames: fileNames(m.files),
		// The markup alternative travels with the plain one: both are the
		// message, and the fingerprint stamped from this request is what the
		// transmit phase later compares the wire against.
		HTMLBody: m.htmlBody,
		// Staging refuses this body if a recipient resolves to marketing and
		// the body was composed without the advertising duties.
		OmitsAdvertisingDuties:   !m.advertising,
		CarriesAdvertisingDuties: m.advertising,
		SendingEntity:            m.in.SendingEntity,
	}
}

// evidence is what the caller offered, with the anchor filled in from the
// origin when they named no activity themselves.
//
// Derived rather than demanded: a rep replying in the compose window names
// nothing, and asking them to would be asking them to restate what the send
// already knows. A caller that DID name an activity keeps theirs — they may be
// pointing at an earlier message in the thread than the one being answered.
func (m outboundMessage) evidence(origin SendOrigin) commsauthz.Evidence {
	e := m.in.Evidence
	if e.ActivityID == (ids.UUID{}) {
		e.ActivityID = origin.anchor.UUID
	}
	return e
}

// statedCountries keeps the sender's statements about addresses this message
// carries; an entry about any other address decides nothing and is not named.
func (m outboundMessage) statedCountries() []commsauthz.CountryOverride {
	var out []commsauthz.CountryOverride
	for _, addr := range m.in.Recipients {
		out = append(out, commsauthz.CountryOverridesFor(m.in.Evidence.RecipientCountries, addr)...)
	}
	return out
}

// linkedRecordIDs names the records this message is filed under, which is where
// a deal, an invoice or a contract validator looks when the caller named none.
func linkedRecordIDs(links []ActivityLinkInput) []ids.UUID {
	out := make([]ids.UUID, 0, len(links))
	for _, l := range links {
		out = append(out, l.EntityID)
	}
	return out
}

// fileNames are the names of the files a message carries.
func fileNames(files []OutboundFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Filename)
	}
	return out
}
