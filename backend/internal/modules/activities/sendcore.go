// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The send itself, in the two halves every caller shares: the preparation that
// reads live state and passes the gates, and the transaction that writes.
//
// They are split because a scheduled send fires from a worker and must hold its
// own row's lock across the write (ADR-0104 §3). An immediate send and a
// deferred one therefore run byte-identical writes, rather than two copies of
// them that drift.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// SendEmail runs the governed send: origin resolution → the guard sequence
// above → deliverability → the outbound activity and its delivery, committed
// together in the write shape.
//
// There is exactly one send. A reply and an account-started message differ
// only in the origin they arrive with (ADR-0087 §1); every invariant below
// the resolution — the authorization order, the consent gate, deliverability,
// identity minting, single-transaction staging — is reached by both.
func (s *Store) SendEmail(ctx context.Context, origin SendOrigin, in SendEmailInput, gate ConsentGate, stager DeliveryStager) (crmcontracts.Activity, error) {
	// A replacement files its typed addresses in the transaction that accepts
	// it, so a refused one leaves no contact. A plain send files them first.
	replacing := !in.Replaces.IsZero()
	preparer := s
	if replacing {
		preparer = s.withoutFiling()
	}
	prepared, err := preparer.PrepareSend(ctx, origin, in, gate, stager)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	var sent crmcontracts.Activity
	if err := s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		sent = crmcontracts.Activity{}
		if err := s.replaceScheduledTx(ctx, tx, in.Replaces); err != nil {
			return err
		}
		if err := lockRepeatedTx(ctx, tx, in.Repeats); err != nil {
			return err
		}
		if replacing {
			if err := s.fileTypedRecipientsTx(ctx, tx, origin, in.Recipients); err != nil {
				return err
			}
		}
		sent, err = s.SendPreparedTx(ctx, tx, origin, prepared, stager)
		return err
	}); err != nil {
		return crmcontracts.Activity{}, s.answerRefusal(ctx, origin, in, stager, err, !replacing)
	}
	return sent, nil
}

// answerRefusal turns a failed send or schedule into the answer the sender
// reads. A consent refusal is held and recorded, so its review binds to a
// message a human can resume. Any other failure comes back unchanged.
//
// The hold comes first because the review's foreign key names the held row.
// hold is false for a schedule or a replacement. It stays in the composer, and
// the answer names the refused recipients without a hold, review or audit row.
func (s *Store) answerRefusal(ctx context.Context, origin SendOrigin, in SendEmailInput, stager DeliveryStager, err error, hold bool) error {
	if !hold {
		return refuseWithoutReview(stager, err)
	}
	held := s.holdRefusedSend(ctx, origin, in, err)
	if held.erased {
		return err
	}
	refusal := recordRefusal(ctx, stager, err, held.id)
	if held.reused {
		refusal = &repeatedSendError{refusal: refusal}
	}
	return refusal
}

// PreparedSend is one message with every live read already done and every gate
// already passed — rendered, snapshotted, and ready to be written.
//
// It exists because a scheduled send fires from a worker rather than a request,
// and the fire must hold the scheduled row's lock across the same writes an
// immediate send performs (ADR-0104 §3). Splitting preparation from the write
// lets both callers share this one transaction body instead of growing a second
// copy of it that would drift. The approval release is the third such caller:
// approvals.RedeemAndApply owns a transaction, spends the single-use redemption
// in it, and hands the effect that same tx — so a released draft either burns
// its authority AND writes, or does neither.
//
// The two halves are EXPORTED for that third caller, and the boundary between
// them is load-bearing rather than stylistic. PrepareSend reads through the
// STORE, not through a caller's transaction — GetActivity opens its own
// (activity.go) — so running it inside somebody else's transaction acquires a
// SECOND pool connection while the first is held. Under load that is not slow,
// it is stuck: every connection held by a transaction waiting for another.
//
// Its fields stay unexported: a caller outside this package may carry one from
// PrepareSend to SendPreparedTx and may not forge one, so there is no way to
// reach the write half with a message no gate ever saw.
type PreparedSend struct {
	in        SendEmailInput
	message   outboundMessage
	messageID string
	// origin is kept so a caller can ask what this send would be authorized as
	// WITHOUT staging it. The whole request the engine judges is derivable from
	// the prepared message plus the origin, and rebuilding it anywhere else
	// would be a second reading of one message.
	origin SendOrigin
}

// Authorization is the question the engine will be asked about this send.
//
// Exposed so a pre-flight can ask it early — a held draft waits in an approval
// inbox, and a refusal only helps while the approver can still act on it. It is
// the SAME value the delivery carries at staging, from the same builder, so an
// early answer and the real one cannot be about different messages.
func (p PreparedSend) Authorization() commsauthz.Request {
	return p.message.authorization(p.origin)
}

// PrepareSend runs everything an outbound send needs BEFORE it writes: origin
// resolution, the guard sequence, the sign-off, deliverability, attachment
// snapshots, markup sanitizing and the sender's display name.
//
// Every one of these is a live read of state that may have changed since a
// scheduled message was composed, which is exactly why a scheduled send runs
// them again at fire rather than trusting what it froze (ADR-0104 §2).
func (s *Store) PrepareSend(ctx context.Context, origin SendOrigin, in SendEmailInput, gate ConsentGate, stager DeliveryStager) (PreparedSend, error) {
	return s.prepareRenderedSend(ctx, origin, in, gate, func() error {
		if stager == nil {
			return errNoDeliveryStager
		}
		return nil
	})
}

func (s *Store) prepareRenderedSend(ctx context.Context, origin SendOrigin, in SendEmailInput, gate ConsentGate, checkDelivery func() error) (PreparedSend, error) {
	links, err := origin.Resolve(ctx, s)
	if err != nil {
		return PreparedSend{}, err
	}
	if in.changedAudience() {
		return PreparedSend{}, &changedFollowUp{}
	}
	// Resolved once, so the sign-off, the footer and the consent decision name
	// one entity, and staging stores the one this message was composed for.
	if in.SendingEntity.IsZero() {
		if in.SendingEntity, err = s.sendingEntity(ctx); err != nil {
			return PreparedSend{}, err
		}
	}
	provider, connection, err := s.refuseUnsendable(ctx, in, origin.anchor, gate, checkDelivery)
	if err != nil {
		return PreparedSend{}, err
	}
	if err := s.fileTypedRecipients(ctx, origin, in.Recipients); err != nil {
		return PreparedSend{}, err
	}

	// Who the recipient sees this is from, read ONCE: the From header and a
	// closing's name line both carry it, and two reads could give two names.
	fromName, err := s.senderDisplayName(ctx)
	if err != nil {
		return PreparedSend{}, err
	}

	// The sender's own sign-off, appended by the SERVER rather than written by
	// the model or typed by the rep.
	//
	// Every drafting prompt in this product tells the model not to write one,
	// so this is the only sign-off a message carries; a human sender with no
	// signature gets a plain closing with their name rather than none.
	//
	// Before deliverability, so the sign-off sits under the message and ABOVE
	// the unsubscribe footer. A sign-off below the legal footer reads as part of
	// it, which is the arrangement every mail client's own "signature before
	// quoted text" setting exists to avoid.
	sign, err := s.signOffAs(ctx, in.Body, in.Subject, fromName, in.SendingEntity)
	if err != nil {
		return PreparedSend{}, err
	}
	signed := sign.under(in.Body)

	// The files, resolved to snapshots while the sender's read gate applies.
	// One file that cannot be resolved refuses the send: a message with fewer
	// files than attached is one nobody is told is wrong. Resolved before
	// deliverability, because the engine reads the file names for an offer.
	files, err := s.PreviewSendAttachments(ctx, in.AttachmentIDs)
	if err != nil {
		return PreparedSend{}, err
	}

	// Deliverability is derived here, after the gates, so both transports
	// get it and neither can send marketing mail without it.
	surface, err := surfaceForRecipients(ctx, in, origin, links, files, gate)
	if err != nil {
		return PreparedSend{}, err
	}
	derived, err := s.deliverability(ctx, signed, in.Subject, in.Recipients, in.Evidence.RecipientCountries, surface, in.SendingEntity, s.footerLanguage(ctx, in.Body, in.Subject))
	if err != nil {
		return PreparedSend{}, err
	}
	in.Evidence = footerEvidence(in.Evidence, derived, strings.TrimPrefix(derived.recorded, signed))
	messageID := MintMessageID(s.messageIDDomain())

	// Caller markup is filtered BEFORE anything of ours is added to it, so the
	// signature and the unsubscribe footer below are not themselves subject to
	// a filter they would only ever pass — and so what the allowlist judges is
	// exactly what the caller sent.
	safeHTML, err := SanitizeOutboundHTML(in.HTMLBody)
	if err != nil {
		return PreparedSend{}, err
	}
	authoredHTML := safeHTML
	safeHTML = withTemplateMarkup(safeHTML, in.Body, sign)

	// The markup alternative gets the SAME sign-off and the same unsubscribe
	// footer, in its own syntax. Two alternatives of one message that disagreed
	// would be two messages, and which one the recipient reads is their client's
	// decision rather than ours — including whether they can unsubscribe.
	htmlBody := signedHTML(safeHTML, sign, derived)

	authored, err := newAuthorship(in, origin, sign.authored(in.Body), authoredHTML)
	if err != nil {
		return PreparedSend{}, err
	}
	return PreparedSend{
		in:        in,
		messageID: messageID,
		origin:    origin,
		message: outboundMessage{
			in:              in,
			messageID:       messageID,
			fromName:        fromName,
			body:            derived.transmitted,
			recordedBody:    derived.recorded,
			htmlBody:        htmlBody,
			inlineLogoKey:   sign.LogoKey,
			files:           files,
			listUnsubscribe: derived.listUnsubscribe,
			advertising:     surface.disclosureCategory() == commsauthz.CategoryMarketing,
			to:              ToRecipients(in.Recipients, in.Cc, in.Bcc),
			links:           links,
			provider:        provider,
			connection:      connection,
			authored:        authored,
		},
	}, nil
}

// withTemplateMarkup gives a plain message the HTML part a template sign-off
// needs. A template signs in markup, so the part carries the message's own text
// and the formatted sign-off under it.
func withTemplateMarkup(safeHTML, body string, sign SignOff) string {
	if safeHTML == "" && sign.HTML != "" {
		return "<p>" + htmlLines(body) + "</p>"
	}
	return safeHTML
}

// SendPreparedTx writes one prepared send: the outbound activity, its delivery,
// and the draft outcome, in the CALLER's transaction.
//
// It takes the transaction rather than opening one so a scheduled send can hold
// its own row's lock across these writes and transition it in the same commit
// (ADR-0104 §3). An immediate send passes a transaction it opened itself, so
// both paths produce byte-identical writes and DRAFT-AC-N-7's invariant — one
// activity, one delivery, one job, or none of them — holds for both.
func (s *Store) SendPreparedTx(ctx context.Context, tx pgx.Tx, origin SendOrigin, p PreparedSend, stager DeliveryStager) (crmcontracts.Activity, error) {
	// A reply's anchor is re-read under a lock FIRST, because everything below
	// derives from it: threading() does not filter archived rows, so an anchor
	// archived since preparation would otherwise be threaded onto silently.
	// It runs before the recipient probe for the same reason that probe runs
	// after the consent gate — the caller learns the row-scope answer about the
	// record they named before anything answers about anybody else.
	if err := origin.holdReplyAnchor(ctx, tx); err != nil {
		return crmcontracts.Activity{}, err
	}
	if err := s.lockFollowUpTx(ctx, tx, origin.anchor.UUID, p.in); err != nil {
		return crmcontracts.Activity{}, err
	}
	// An account-started send names its own addressees, so each must
	// belong to someone this sender can read (ADR-0087 §2). It runs
	// AFTER the consent gate: the gate is the recipients' own answer
	// about being written to at all, and a caller must not learn that a
	// stranger withheld consent by watching which of two refusals a
	// typed address produces.
	if err := s.resolveRecipients(ctx, tx, origin, p.in.Recipients); err != nil {
		return crmcontracts.Activity{}, err
	}
	chain, err := origin.threading(ctx, tx, p.messageID, *maskedText(&p.in.Subject))
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	// A second tab must see the exact anchor even if this conversation
	// had no provider thread key. A different topic needs a new message.
	if p.in.FollowUpGuard != nil {
		if chain.splitFrom != "" {
			return crmcontracts.Activity{}, &changedFollowUp{topic: true}
		}
		chain.answers = origin.anchor.UUID
	}
	record := p.message.activity(chain)
	record.answers = origin.answeredActivity()
	sent, _, err := logActivityInTx(ctx, tx, record)
	if err != nil {
		return crmcontracts.Activity{}, err
	}
	if err := stager.StageTx(ctx, tx, p.message.delivery(ids.UUID(sent.Id), chain, origin)); err != nil {
		return crmcontracts.Activity{}, err
	}
	sentID := ids.From[ids.ActivityKind](ids.UUID(sent.Id))
	if err := fileSentUploadsTx(ctx, tx, sentID, p.message.files, categoryEmailAttachment); err != nil {
		return crmcontracts.Activity{}, err
	}
	// in.Body, not message.body: the judgment is about the text the HUMAN
	// approved, and the two differ once a footer is applied. The reason
	// in.Body still holds that text is that deliverability() returns a NEW
	// local and never rewrites in — the transmitted body is that derived
	// local. So this is correct because in is immutable, NOT because of
	// where the footer is applied relative to this call, and moving the
	// transaction boundary does not make it wrong.
	if err := s.recordDraftOutcome(ctx, tx, p.in.DraftRef, p.in.Body); err != nil {
		return crmcontracts.Activity{}, err
	}
	if err := discardComposedDraftTx(ctx, tx, p.in.MailDraftID, origin); err != nil {
		return crmcontracts.Activity{}, err
	}
	if len(p.message.files) == 0 {
		return sent, nil
	}
	// The answer counts the attachments this send just filed on the message.
	return readActivityAt(ctx, tx, sentID, storekit.LiveOnly, s.now())
}

// sendingEntity is the legal entity the acting sender sends for, by the
// resolver consent and contacts ask the same question through.
func (s *Store) sendingEntity(ctx context.Context) (ids.UUID, error) {
	var entity ids.UUID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		entity, err = storekit.LegalEntityOf(ctx, tx, storekit.SenderOf(ctx))
		return err
	})
	return entity, err
}

func footerEvidence(evidence commsauthz.Evidence, derived sendDeliverability, footer string) commsauthz.Evidence {
	evidence.FooterPreview = nil
	evidence.FooterFindings = derived.footerFindings
	for _, line := range derived.disclosures {
		if !line.Missing() {
			evidence.FooterPreview = append(evidence.FooterPreview, line.Text)
		}
	}
	evidence.FooterDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(footer)))
	return evidence
}
