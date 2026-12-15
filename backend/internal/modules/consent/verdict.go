// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// The one answer to "may we write to this contact for this purpose", and the
// reason for it.
//
// It exists so the composer's preview and the dispatcher's transmit-time check
// cannot drift. Two implementations of the same question are two questions, and
// the one that stops matching looks exactly like the one that still does — a
// preview that says "allowed" over a send that refuses is worse than no preview
// at all, because the rep has already written the message.
//
// ADR-0098 is the ruling this encodes: not every purpose is consent-gated.
// Individual business correspondence is not advertising under UWG §7, and its
// lawful basis is Art 6(1)(b)/(f). Consent, with its German evidence standard,
// belongs to marketing. Treating a reply to somebody who wrote to us as a
// consent violation is a frame that is legally wrong and that every rep
// correctly ignores, which is worse than useless.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension/messaging"
)

// Class decides which question a purpose answers to.
type Class string

const (
	// ClassBusinessCorrespondence is 1:1 mail: replies, meeting follow-ups,
	// answers to their own question. Allowed on a qualifying event, no consent
	// object consulted.
	ClassBusinessCorrespondence = Class(messaging.PurposeClassBusinessCorrespondence)
	// ClassTransactional is invoices and account notices — allowed while the
	// business relationship exists.
	ClassTransactional = Class(messaging.PurposeClassTransactional)
	// ClassMarketing is »Werbung« read broadly: newsletters, campaigns, and
	// feedback requests. Express consent with double-opt-in proof, or the
	// existing-customer route where the pack grants it.
	ClassMarketing = Class(messaging.PurposeClassMarketing)
	// ClassPhoneOutreach is specced and dormant — no call provider is wired.
	// The purpose exists so the model is complete, not because a path uses it.
	ClassPhoneOutreach = Class(messaging.PurposeClassPhoneOutreach)
)

// Verdict is the effective answer for one contact and one purpose.
type Verdict struct {
	// State is allowed, blocked, or unknown. Unknown is not a soft block: it
	// means no decision is recorded, and the offered action is to REQUEST
	// consent rather than to send anyway.
	State string
	// Reason is the answer in the reader's words — "she wrote to you on 2 May",
	// "opt-out 12 Jul", "no consent recorded". A verdict a rep cannot explain
	// to the contact in front of them is not usable.
	Reason string
	// ReasonCode is Reason as a code, so a screen says it in its reader's
	// language. ReasonAt is the date an objection was recorded, when known.
	ReasonCode string
	ReasonAt   *time.Time
	// Qualifying names the event that flipped correspondence to allowed, when
	// one did. Recording WHICH event is what makes the Art 6(1)(f) balancing
	// accountable rather than merely asserted.
	Qualifying *QualifyingEvent
	// Code names the block in a form code can read, because the engine has to
	// tell an Art. 21 objection from a withdrawal from a deployment fact — and
	// matching on Reason, which is an operator-facing sentence, means an
	// ordinary copy edit silently reclassifies a legal fact.
	Code string
	// Suppression names WHICH communication_suppression kind bound, set only
	// when Code is BlockSuppressed. blockedReasonCode (authorizetransmit.go)
	// reads it rather than guessing: the transmit path re-derives the same
	// answer from the message's own resolved category a moment later
	// (applySuppression), but a caller that reads Code alone — the only one
	// today, and any future one — must not get a block reason this function
	// invented rather than the one the record actually names.
	Suppression string
	// QualifyingDerived marks a Qualifying that was READ OFF the timeline
	// rather than read from a stored row.
	//
	// The distinction is the accountability one. A derived event is
	// re-computed on every call and leaves no trace of what authorized a
	// particular send; ADR-0098 D2 requires the flip be "stamped with which
	// event and when", so the transmit path persists a derived event before it
	// relies on it. The guard preview does not — a preview authorizes nothing,
	// and writing a record because somebody opened a drawer would put a legal
	// fact on the record for a message nobody sent.
	QualifyingDerived bool
	// ExistingCustomer is the sale and declaration a marketing verdict allowed
	// on, when it allowed on the existing-customer route.
	ExistingCustomer *ExistingCustomerGround
}

const (
	// VerdictAllowed proceeds.
	VerdictAllowed = "allowed"
	// VerdictBlocked refuses, and Reason says why.
	VerdictBlocked = "blocked"
	// VerdictUnknown has no decision recorded either way.
	VerdictUnknown = "unknown"
)

// QualifyingEvent is the deterministic thing on the record that makes business
// correspondence lawful.
type QualifyingEvent struct {
	// ID is set on an exchange recorded by hand, which is the one kind a
	// caller may later retract.
	ID   string
	Kind string
	// AsksForQuote and Retracted are read on a hand-recorded exchange only.
	AsksForQuote     bool
	Retracted        bool
	OccurredAt       time.Time
	SourceEntityType string
	SourceEntityID   string
	Note             string
}

// PurposeRow is one configured purpose, as both callers read it.
type PurposeRow struct {
	ID          string
	Key         string
	Label       string
	Class       Class
	RequiresDOI bool
}

// MarketingContext is what a marketing verdict needs beyond the contact and the
// purpose: the exception this installation's jurisdiction grants.
//
// Passed in for the reason `since` is passed in: resolving it needs a settings
// read, and the verdict reads no settings.
type MarketingContext struct {
	Exception *messaging.MarketingException
	// SendingEntity is the legal entity the message goes out for. The
	// existing-customer route counts only a sale that entity made.
	SendingEntity ids.UUID
	// OptOut says the recipient's country allows advertising until they refuse.
	// A refusal on record has already blocked before it is read.
	OptOut bool
	// Member is the sending member, whose own standing mark on the contact may
	// count. Zero for a send no member stands behind, and then no mark does.
	Member ids.UUID
	// OneToOne says the message has no addressee besides this recipient. A mark
	// admits a mail the member writes to that one contact, so a copy to anyone
	// else, and any list, bulk or sequence send, is left to the record's grounds.
	OneToOne bool
}

// sentBy names who sends and whether the message has one addressee.
func (m MarketingContext) sentBy(member ids.UUID, oneToOne bool) MarketingContext {
	m.Member, m.OneToOne = member, oneToOne
	return m
}

// VerdictForRecipient is the decision. The guard endpoint and the transmit gate
// share its body (verdictFor), so a preview and a send answer with one code.
//
// The order of the checks is the ruling, and it is not rearrangeable: an
// objection is evaluated FIRST and overrides every basis below it, including
// legitimate interest, including a qualifying event, including §7(3). For
// direct marketing Art 21(2)–(3) is absolute — there is no balancing and no
// override toggle, so there is no branch here that can reach past a
// suppression.
//
// `since` is how far back a qualifying event still supports an UNPROMPTED
// message — the reply window, resolved by Store.packRulesFor so the send path and
// the guard endpoint answer on the same span. It is passed rather than computed
// here because computing it needs the installation's country, and this function
// is deliberately free of settings reads: a rep holds no settings-read grant
// and a gated read inside the verdict would fail a send with a 500 rather than
// an answer about consent.
//
// VerdictForRecipient is the form that authorizes. It names the address the
// message goes to, so a request a merge carried over counts only for its own
// addresses (requestCoversSQL). GuardVerdictForContact answers about the
// contact as a whole and only feeds the advisory guard read.
func VerdictForRecipient(ctx context.Context, tx pgx.Tx, contactID, address string, purpose PurposeRow, since, asOf time.Time, marketing MarketingContext) (Verdict, error) {
	return verdictFor(ctx, tx, contactID, &address, purpose, since, asOf, marketing)
}

// GuardVerdictForContact is the contact-wide answer the guard endpoint shows.
// It never authorizes a send: every send path asks VerdictForRecipient.
func GuardVerdictForContact(ctx context.Context, tx pgx.Tx, contactID string, purpose PurposeRow, since, asOf time.Time, marketing MarketingContext) (Verdict, error) {
	return verdictFor(ctx, tx, contactID, nil, purpose, since, asOf, marketing)
}

// verdictFor is the decision. address nil asks about the contact as a whole.
// since opens the reply window and asOf is the clock it was measured from.
func verdictFor(ctx context.Context, tx pgx.Tx, contactID string, address *string, purpose PurposeRow, since, asOf time.Time, marketing MarketingContext) (Verdict, error) {
	suppressed, at, err := objectionStands(ctx, tx, contactID, purpose.ID)
	if err != nil {
		return Verdict{}, err
	}
	if suppressed {
		return said(Verdict{State: VerdictBlocked, ReasonCode: ReasonObjection, ReasonAt: knownDate(at), Code: BlockObjection}), nil
	}

	// The same communication_suppression table the transmit gate reads
	// (liveSuppression, authorizetransmit.go), so this preview cannot say
	// "allowed" a moment before the real send refuses. It is not the
	// contact_consent read above. That read is this purpose's own recorded
	// state. This one binds by category whatever was ever granted, so an Art. 21
	// objection blocks marketing although nobody withdrew consent in words.
	//
	// No address: this answers about the contact in general, as a guard read
	// asks. An address-level hard bounce on a stale mailbox must not read as
	// "this contact is blocked" when they have another channel on file. A stop
	// on every address they have does block them.
	stop, binds, err := stopHolding(ctx, tx, contactID, address, purpose)
	if err != nil {
		return Verdict{}, err
	}
	if binds {
		return said(Verdict{State: VerdictBlocked, ReasonCode: suppressionReasonCode(stop.Kind), Code: BlockSuppressed, Suppression: stop.Kind}), nil
	}

	switch purpose.Class {
	case ClassTransactional:
		// Art 6(1)(b): the contract itself is the basis. Nothing to consult.
		return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonContractNotice}), nil

	case ClassBusinessCorrespondence:
		return correspondenceVerdict(ctx, tx, contactID, address, purpose, since, asOf, marketing)

	case ClassPhoneOutreach:
		// Dormant by decision: the purpose exists so the model is complete. A
		// surface that offered it would offer a path nothing implements.
		return said(Verdict{State: VerdictBlocked, ReasonCode: ReasonNoCallPath, Code: BlockNoChannel}), nil

	default:
		return marketingVerdict(ctx, tx, contactID, address, purpose, marketing)
	}
}

// correspondenceVerdict answers for ordinary business correspondence: the
// contact's own recorded answer first, and only then what the record implies.
//
// THE ORDER IS THE FIX. This arm used to read qualifying events alone, so an
// explicit `granted` row authorized nothing: a contact who had said in as many
// words that we may write to them was refused until they happened to send an
// inbound message, while one inbound message opened every unrelated send. A
// recorded answer is the strongest thing a subject can give us about their own
// correspondence, and reading it second — or, as here, not at all — inverted
// that.
//
// A withdrawal needs no branch here. objectionStands runs before this for every
// class and every purpose, so a withdrawn row has already blocked.
//
// The implied arm below is unchanged and stays second: it is the Art 6(1)(f)
// reading of a relationship the subject started, and it is what answers for the
// overwhelming majority of contacts, who never record an answer either way.
func correspondenceVerdict(ctx context.Context, tx pgx.Tx, contactID string, address *string, purpose PurposeRow, since, asOf time.Time, marketing MarketingContext) (Verdict, error) {
	entity := marketing.SendingEntity
	// requiresDOI is passed as the purpose declares it rather than as a
	// constant false. Correspondence does not demand the round trip today, and
	// hard-coding that here would silently ignore an installation that turned
	// it on for this purpose.
	state, granted, err := recordedState(ctx, tx, contactID, purpose.ID, purpose.RequiresDOI)
	if err != nil {
		return Verdict{}, err
	}
	if granted {
		return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonSaidWeMayWrite}), nil
	}
	if state == string(StateGranted) && purpose.RequiresDOI {
		// Granted but never confirmed, on an installation that demands the
		// round trip for this purpose. Falling through to the implied arm
		// would let the timeline supply what the confirmation did not.
		return said(Verdict{State: VerdictBlocked, ReasonCode: ReasonUnconfirmedDOI, Code: BlockUnconfirmedDOI}), nil
	}
	// The sending member's own standing mark, ahead of the timeline: it needs no
	// stamp and holds without a window. It is read only here, so only business
	// correspondence ever sees it.
	mark, known, err := knownPersonallyMark(ctx, tx, contactID, address, marketing)
	if err != nil {
		return Verdict{}, err
	}
	if known {
		return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonKnownPersonally, Qualifying: &mark}), nil
	}
	event, source, err := latestQualifyingEvent(ctx, tx, contactID, since, asOf, address, entity)
	if err != nil {
		return Verdict{}, err
	}
	if source == sourceNone {
		// Nothing on file to balance, so this is not the easy Art 6(1)(f) case:
		// nobody has decided. "Never" and "not lately" read alike, because a
		// lapse message invites hunting for an expiry instead of a lawful basis.
		return said(Verdict{State: VerdictUnknown, ReasonCode: ReasonNoConnection}), nil
	}
	return said(Verdict{
		State:             VerdictAllowed,
		ReasonCode:        ReasonQualifyingEvent,
		Qualifying:        &event,
		QualifyingDerived: source == sourceDerived,
	}), nil
}

// marketingVerdict is the strict arm, unchanged in strictness by ADR-0098. It
// needs express consent with the DOI round-trip, or the existing-customer route
// where the pack grants it (existingcustomerroute.go). There is no
// legitimate-interest escape for marketing email, B2C or B2B, and the product
// does not offer the toggle.
func marketingVerdict(ctx context.Context, tx pgx.Tx, contactID string, address *string, purpose PurposeRow, marketing MarketingContext) (Verdict, error) {
	state, granted, err := recordedState(ctx, tx, contactID, purpose.ID, purpose.RequiresDOI)
	if err != nil {
		return Verdict{}, err
	}
	if granted {
		return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonConsentConfirmed}), nil
	}
	if state == string(StateWithdrawn) {
		return said(Verdict{State: VerdictBlocked, ReasonCode: ReasonConsentWithdrawn, Code: BlockWithdrawn}), nil
	}
	if marketing.OptOut {
		return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonOptOutAllowed}), nil
	}
	if state == string(StateGranted) && purpose.RequiresDOI {
		// Granted but never confirmed. The BGH evidence standard is the whole
		// point of double opt-in, so an unconfirmed grant is not proof and does
		// not send.
		return said(Verdict{State: VerdictBlocked, ReasonCode: ReasonUnconfirmedDOI, Code: BlockUnconfirmedDOI}), nil
	}
	// A withdrawal returned above, so a customer who once consented and then
	// withdrew never reaches the route that needs no consent.
	if marketing.Exception != nil {
		ground, err := existingCustomerGround(ctx, tx, contactID, address, purpose.ID, marketing.SendingEntity)
		if err != nil {
			return Verdict{}, err
		}
		if ground != nil {
			return said(Verdict{State: VerdictAllowed, ReasonCode: ReasonExistingCustomer, ExistingCustomer: ground}), nil
		}
		return said(Verdict{State: VerdictUnknown, ReasonCode: ReasonNoConsentExceptionNotOffered}), nil
	}
	return said(Verdict{State: VerdictUnknown, ReasonCode: ReasonNoConsent}), nil
}

// objectionStands asks whether an opt-out, unsubscribe or Art 21 objection is
// on the record for this purpose.
//
// The state row says THAT they objected; the append-only proof ledger says
// when. The date is read from the ledger's newest withdrawal rather than from
// the state row, which carries only the capture time of whatever decision is
// current — on a contact who granted after withdrawing, that timestamp names
// the grant, and a refusal quoting it would cite the wrong day back to a rep
// standing in front of the customer.
//
// A missing ledger row does not soften the answer: the state is the authority
// for the verdict, and a zero time renders as an objection whose date this
// installation cannot evidence.
func objectionStands(ctx context.Context, tx pgx.Tx, contactID, purposeID string) (bool, time.Time, error) {
	var state string
	err := tx.QueryRow(ctx, `
		SELECT pc.state FROM contact_consent pc
		WHERE pc.contact_id = $1 AND pc.purpose_id = $2`, contactID, purposeID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, fmt.Errorf("read the objection state: %w", err)
	}
	if state != string(StateWithdrawn) {
		return false, time.Time{}, nil
	}
	var at time.Time
	err = tx.QueryRow(ctx, `
		SELECT ce.captured_at FROM consent_event ce
		WHERE ce.contact_id = $1 AND ce.purpose_id = $2 AND ce.new_state = 'withdrawn'
		ORDER BY ce.captured_at DESC
		LIMIT 1`, contactID, purposeID).Scan(&at)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, time.Time{}, fmt.Errorf("read the objection's proof: %w", err)
	}
	return true, at, nil
}

// recordedState reads the contact's own decision for this purpose, and whether
// it satisfies the DOI round-trip when the purpose demands one.
//
// issuance_trigger IS NOT NULL is what separates a confirmation from a claim of
// one. It is set where a mailbox proof stood in for the round trip: the subject
// spent a link that had been mailed to their own live primary address. That
// proof can only be claimed by the confirm submit, past the spend of the link
// that earns it.
//
// Held by: TestOnlyTheConfirmSubmitClaimsAProvenMailbox
// (backend/gates/mailboxproofwriters_test.go)
//
// It is NULL on the rows the retired operator-token endpoint produced, which
// returned the plaintext to the operator and accepted it straight back, so one
// contact could mint and redeem a confirmation the subject never saw. Those rows
// stay on the proof log as the history they are, and authorize no send.
func recordedState(ctx context.Context, tx pgx.Tx, contactID, purposeID string, requiresDOI bool) (string, bool, error) {
	return recordedStateFor(ctx, tx, subjectColumnContact, contactID, purposeID, requiresDOI)
}

// PurposesForGuard lists the purposes a guard read reports on, in a fixed order
// so the rail card does not reshuffle between visits.
func PurposesForGuard(ctx context.Context, tx pgx.Tx) ([]PurposeRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, key, label, class, requires_double_opt_in
		FROM consent_purpose
		WHERE archived_at IS NULL
		ORDER BY CASE class
		           WHEN 'business_correspondence' THEN 0
		           WHEN 'transactional' THEN 1
		           WHEN 'marketing' THEN 2
		           ELSE 3
		         END, key`)
	if err != nil {
		return nil, fmt.Errorf("list the consent purposes: %w", err)
	}
	defer rows.Close()
	var out []PurposeRow
	for rows.Next() {
		var p PurposeRow
		if err := rows.Scan(&p.ID, &p.Key, &p.Label, &p.Class, &p.RequiresDOI); err != nil {
			return nil, fmt.Errorf("scan a consent purpose: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the consent purposes: %w", err)
	}
	return out, nil
}

// stopHolding is the live stop that blocks purpose, if one does. With no
// address the question is about the contact as a whole. Then a stop on every
// address the contact has holds them as a stop on the contact does.
func stopHolding(ctx context.Context, tx pgx.Tx, contactID string, address *string, purpose PurposeRow) (liveStop, bool, error) {
	if address != nil {
		stops, err := liveSuppression(ctx, tx, contactID, connector.Recipient{})
		if err != nil {
			return liveStop{}, false, err
		}
		return stopBindingPurpose(stops, purpose)
	}
	contactStops, perAddress, err := liveStopsOfContact(ctx, tx, contactID)
	if err != nil {
		return liveStop{}, false, err
	}
	return stopBindingContact(contactStops, perAddress, purpose)
}
