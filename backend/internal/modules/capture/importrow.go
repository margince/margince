// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Which mailbox a message came from, recorded once per mailbox rather than
// once per message.
//
// The activity row can only name ONE importer — captured_by is a single string,
// stamped by whichever sync landed the message first. Every seat whose mailbox
// also delivered it left no trace, and so had no way to say anything about it:
// no posture, no verdict, no hold. capture_import is that trace.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// recordImportTx records that this seat's mailbox delivered this message, or
// the shared mailbox this run syncs did.
//
// Written on every capture of the message, not only the one that created the
// activity row: the second mailbox to deliver a message is exactly the case the
// table exists for, and it reaches this code through the replay path, where the
// activity already exists and nothing else is written.
//
// Recapture fills missing transport timestamps and a missing Bcc fact, and adds
// a new delivering connector. It never resets the posture, the verdict or a Bcc
// fact already judged.
func recordImportTx(
	ctx context.Context, tx pgx.Tx, activityID ids.ActivityID,
	ownerUserID ids.UUID, provider string, birth birthDecision, receivedAt, sourceAt time.Time,
	bccOnly *bool, providerMessageID string,
) error {
	who, ok := importerOf(ctx, ownerUserID)
	if !ok {
		// No seat and no shared mailbox behind this capture. A row keyed on
		// nobody would claim an importer that does not exist.
		return nil
	}
	// delivered_by names this seat's connection and the generation of its bound account.
	// provider_received_at is the provider's own arrival time in THIS seat's
	// mailbox (connector.NormalizedRecord.ProviderReceivedAt), NULL when the
	// transport stated none or stated one outside the storable range. It is
	// what proves the mail was already held before the seat connected the
	// mailbox (contacts.receivedBeforeConnectedTx).
	var received, occurred *time.Time
	if !receivedAt.IsZero() && datasource.InstantInRange(receivedAt) {
		received = &receivedAt
	}
	if !sourceAt.IsZero() && datasource.InstantInRange(sourceAt) {
		occurred = &sourceAt
	}
	deliveringProvider, deliveringConnection := provider, runConnection(ctx)
	if seat, onSeat := chatSeatOf(ctx); onSeat {
		var err error
		if deliveringProvider, err = chatSeatProviderTx(ctx, tx, seat); err != nil {
			return err
		}
		deliveringConnection = &seat
	}
	query := `
        INSERT INTO capture_import (activity_id, ` + who.column + `, posture_at_import, verdict_status, verdict_reason, verdict_reasons,
                                    provider_received_at, source_occurred_at, delivered_by, bcc_only, provider_message_ids, legal_entity_id, mail_due_at)
        VALUES (@activity, @importer, NULLIF(@import_posture, ''), NULLIF(@verdict_status, ''), NULLIF(@verdict_reason, ''), @verdict_reasons, @received, @occurred,
                ARRAY(SELECT ` + storekit.MailboxMarkSQL("c") + ` FROM capture_connection c WHERE ` + who.connection + `),
                @bcc, ` + storekit.ConnectionMessageKeysSQL(who.connection, "@message") + `,
                (SELECT c.legal_entity_id FROM capture_connection c WHERE ` + who.connection + `),
                CASE WHEN @enqueue AND EXISTS(SELECT 1 FROM activity WHERE id=@activity AND kind='email' AND restricted_at IS NULL AND archived_at IS NULL AND audience IS NOT NULL) THEN now() END)
        ON CONFLICT ` + who.conflict + ` DO UPDATE SET
         provider_received_at = coalesce(capture_import.provider_received_at, EXCLUDED.provider_received_at),
         source_occurred_at = coalesce(capture_import.source_occurred_at, EXCLUDED.source_occurred_at),
         delivered_by = ` + mergedDeliveredBySQL + `,
         bcc_only = coalesce(capture_import.bcc_only, EXCLUDED.bcc_only),
         legal_entity_id = ` + deliveringEntitySQL("capture_import", mergedDeliveredBySQL) + `,
         provider_message_ids = ARRAY(SELECT DISTINCT unnest(capture_import.provider_message_ids || EXCLUDED.provider_message_ids) ORDER BY 1)
        WHERE (capture_import.provider_received_at IS NULL AND EXCLUDED.provider_received_at IS NOT NULL)
           OR (capture_import.source_occurred_at IS NULL AND EXCLUDED.source_occurred_at IS NOT NULL)
           OR (capture_import.bcc_only IS NULL AND EXCLUDED.bcc_only IS NOT NULL)
           OR NOT (EXCLUDED.delivered_by <@ capture_import.delivered_by)
           OR NOT (EXCLUDED.provider_message_ids <@ capture_import.provider_message_ids)`
	args := pgx.NamedArgs{
		"activity": activityID, "importer": who.id, "import_posture": birth.posture,
		"verdict_status": birth.verdictStatus, "verdict_reason": birth.reason, "verdict_reasons": birth.reasons,
		"received": received, "occurred": occurred, "delivering_provider": deliveringProvider, "delivering_connection": deliveringConnection,
		"enqueue": !ownerUserID.IsZero() && MailQueueEnabled(ctx), "bcc": bccOnly, "message": providerMessageID,
	}
	if _, err := tx.Exec(ctx, query, args); err != nil {
		return fmt.Errorf("capture: recording the import of %s: %w", activityID, err)
	}
	return nil
}

// mergedDeliveredBySQL is the mailboxes that delivered an import once the
// arriving one is added.
const mergedDeliveredBySQL = `ARRAY(SELECT DISTINCT unnest(capture_import.delivered_by || EXCLUDED.delivered_by) ORDER BY 1)`

// AudienceRecomputer derives a captured activity's audience from every
// mailbox that imported it. The activities module owns the activity table and
// so owns this derivation; compose injects it, because capture never imports a
// sibling.
//
// Nil is a Sink that records import rows and derives nothing from them. That is
// a real configuration rather than a broken one — a deployment composing capture
// without the timeline still wants the provenance — and it is also what every
// existing test fixture is until it says otherwise.
type AudienceRecomputer func(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) error

// WithAudienceRecompute returns a copy that derives the audience of every
// message it imports from the set of mailboxes that imported it.
func (s *Sink) WithAudienceRecompute(recompute AudienceRecomputer) *Sink {
	c := *s
	c.recomputeAudience = recompute
	return &c
}

// ParticipantNamer completes the names of the contacts an activity's participant
// rows resolved to, from the name the transport gave them. The contacts module
// owns the contact table and so owns that write; compose injects it, because
// capture never imports a sibling — the same shape AudienceRecomputer travels
// on, and for the same reason.
//
// Nil is a Sink that stamps participants and names nobody from them, which is
// what every fixture is until it says otherwise.
type ParticipantNamer func(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) error

// WithParticipantNamer returns a copy that names a resolved attendee from the
// invitation that named them.
func (s *Sink) WithParticipantNamer(name ParticipantNamer) *Sink {
	c := *s
	c.nameParticipants = name
	return &c
}

// LeadScorer scores a lead the sink is about to insert. It answers the opening
// score for the row and a function that writes the first score-history point
// once the row exists. The contacts module owns the scoring and the history
// table, so compose injects it. Nil leaves the database default, which is what
// fixtures get.
type LeadScorer func(ctx context.Context, tx pgx.Tx, title, origin string) (int, func(context.Context, pgx.Tx, ids.LeadID) error, error)

// WithLeadScorer returns a copy that scores every lead it creates.
func (s *Sink) WithLeadScorer(score LeadScorer) *Sink {
	c := *s
	c.scoreLead = score
	return &c
}

// recordThisImport writes the acting seat's import row, makes them a
// participant, and re-derives the audience over the contributors that now
// includes them.
//
// Both writes are idempotent, which is what lets the replay path and the
// creation path call the same function: on a first capture the participant row
// is the one stampCaptureParticipants already wrote, and on a replay it is the
// one this seat never had.
func (s *Sink) recordThisImport(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision,
	memberBound bool,
) error {
	// The import row records which original it read, so a held-back one is
	// stored first. On a new row it is stored already, and this does nothing.
	released, releaseErr := releaseHeldOriginalTx(ctx, tx, rec)
	if releaseErr != nil {
		return releaseErr
	}
	rec = released
	// actor.UserID, the same seat captured_by names and stampCaptureParticipants
	// stamps — NOT capturePrincipal's OnBehalfOf fallback. Every connector
	// principal sets the two equal today, so this changes nothing now; it means
	// a future principal that sets only one cannot write an import row naming a
	// different seat than the one the content gate below just checked.
	owner := actorUserID(ctx)
	// This seat's own credential must actually have DELIVERED the message before
	// they are recorded as having imported it: the import row and the participant
	// row below are both GRANTS to the audience gate, so a seat that could claim
	// somebody else's message would buy the content of correspondence they were
	// never on. What counts as evidence differs by transport, and seatDeliveredTx
	// is where that is argued.
	delivered, err := seatDeliveredTx(ctx, tx, id, rec, memberBound)
	if err != nil {
		return err
	}
	if !delivered {
		// Not this seat's message to claim. The capture already stored nothing
		// (the natural key collided), so there is nothing to undo and nothing to
		// tell the connector: the message is on the timeline, for the contacts it
		// belongs to.
		return nil
	}
	var sourceAt time.Time
	if original, ok := rec.Fields.(ActivityFields); ok && original.Kind == kindEmail {
		sourceAt = original.OccurredAt
	}
	if err := recordImportTx(ctx, tx, id, owner, deliveringConnector(ctx), birth, rec.ProviderReceivedAt, sourceAt,
		fields.judged.bccOnly, rec.ProviderMessageID); err != nil {
		return err
	}
	if err := stampMessageEnds(ctx, tx, id, owner, fields, rec); err != nil {
		return err
	}
	if !internalMailAdmitted(ctx) {
		if err := recordPartyEvidenceTx(ctx, tx, id, owner, deliveringConnector(ctx), rec, fields); err != nil {
			return err
		}
	}
	// The confidentiality question for THIS seat's view of the thread, opened
	// in the same transaction as the message it is about. A message that landed
	// with nobody scheduled to judge it would stay held forever under the
	// classified posture, which is indistinguishable from the product being
	// broken.
	//
	// Only for a message this seat's posture actually holds: an already-open
	// message has nothing for the verdict to open, and asking anyway would
	// spend a model call per message on a `shared` mailbox to reach the answer
	// it already has.
	if !internalMailAdmitted(ctx) {
		if err := openConfidentialityQuestionTx(ctx, tx, id, owner, rec, fields, birth); err != nil {
			return err
		}
	}
	if s.recomputeAudience == nil {
		return nil
	}
	return s.recomputeAudience(ctx, tx, id)
}

// seatDeliveredTx answers the question the import row is owed: did THIS seat's
// own credential deliver this message, or are they merely claiming it did?
//
// Mail answers it with an address (mailboxWasARecipientTx). A chat carries none
// of the seat's addresses, so that arm answers no for every channel message
// there has ever been — which is why a chat has never produced an import row,
// and why a hold on one would have nowhere to be recorded.
//
// For a MEMBER-BOUND transport the credential is the evidence, and it is a
// stronger claim than a header. The extension ingress established both halves
// before capture ran: this member holds one of the unit's user-scoped secrets —
// depositing it is the act that says "act for me here" — and the unit called
// Ingest for that member. Neither fact is in the record.
//
// It is bounded to the seat the row's PROVENANCE names, which on a first capture
// is this seat by construction and on a replay is whoever landed the message
// first. A second member of the same unit is therefore refused, and refusing is
// the safe direction: the core cannot tell a colleague whose own credential also
// delivered the message from one who guessed the first member's source id, and
// the mail path's answer — an address the provider attested delivery to — has no
// channel analogue. When a transport can attest a second delivery, this is the
// arm that learns it; until then a genuine second member reads the conversation
// through their own capture of it, not through this row.
func seatDeliveredTx(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, memberBound bool,
) (bool, error) {
	if _, onSeat := chatSeatOf(ctx); onSeat && !memberBound {
		// A company account's link was approved for this seat, and the capture
		// reached it through that link. No colleague's mailbox is at stake.
		return true, nil
	}
	if !memberBound {
		return mailboxWasARecipientTx(ctx, tx, rec)
	}
	// The zero principal is not special-cased: connectorProvenance renders it as
	// the empty string, which equals no captured_by any capture has written. It
	// cannot arrive here anyway — decideBirthTx refused a member-bound capture
	// naming no member two calls ago, which is where that refusal is spelled and
	// where its message belongs.
	actor, _ := principal.Actor(ctx)
	// restricted_at IS NULL for the reason every other reader of this table
	// carries it: a row under a statutory obligation is out of every ordinary
	// path, and writing an import row against one would hand a seat a grant on a
	// message the obligation has already taken away from them. It answers false
	// rather than an error — the message is on the timeline, held by the
	// obligation, and there is nothing for this capture to add to it.
	var mine bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM activity
			 WHERE id = $1 AND restricted_at IS NULL AND captured_by = $2)`,
		id, connectorProvenance(actor)).Scan(&mine); err != nil {
		return false, fmt.Errorf("capture: reading whose credential landed %s: %w", id, err)
	}
	return mine, nil
}

// arrivalIsProvenTx is replayClaimIsProvenTx, except for a row the identity
// resolve bound. That row is proven already: it is this seat's own, or names a
// proven address of theirs. Two calendars' copies never match byte for byte.
func arrivalIsProvenTx(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, fields ActivityFields, parts []connector.Part, resolved bool,
) (bool, error) {
	if resolved {
		return true, nil
	}
	return replayClaimIsProvenTx(ctx, tx, id, fields, parts)
}

// replayClaimIsProvenTx answers whether this seat may record itself as an
// importer of the message a replay just collided with.
//
// Freely, when the row is already this seat's — SeatHoldsActivityTx carries
// that argument; recording the import then widens nothing, since the audience
// arm admits them already, and their own copies routinely differ from the
// stored row: the provider's copy of a mail they sent, a provider that
// rewrote the identity, a mailbox echoing its own send.
//
// Otherwise only on evidence that the two mailboxes hold ONE message rather than
// two that share a Message-ID: the same subject, body and files. Masked text is
// no such evidence, so masked mail asks maskedReplayIsProvenTx instead.
//
// The address test below cannot answer that on its own. It reads the addresses
// off the record being captured, and on a replay that record is whatever this
// mailbox holds under the colliding id: a seat who mails themselves a message
// stamped with a colleague's Message-ID is on its To line by construction, and
// the import row it then earned is a content grant on the colleague's mail.
// Matching the content closes that: the forger can type the header, not the
// message they are after. The content is the subject, the body AND every file
// the stored row carries — an attachment-only message stores no body at all, so
// a subject and an empty body alone would let a forger who saw a reply's
// "Re: ..." line claim the attachment. Each stored file's checksum must be one
// this capture carried, digested the way capturedfiles writes it.
//
// Compare empty fields as NULL, as the insert does. Two copies can
// differ after redaction, manual edits or a list adding a personal footer.
// A filename without a checksum is private and cannot prove a match.
func replayClaimIsProvenTx(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, fields ActivityFields, parts []connector.Part,
) (bool, error) {
	carried := carriedChecksums(parts)
	// The importer the row would name, as recordThisImport writes it. With
	// neither a seat nor a shared mailbox there is no row and so no grant. A
	// shared mailbox's row grants its whole reader team, so it is proven too.
	seat := actorUserID(ctx)
	shared, isShared := sharedMailboxOf(ctx)
	if seat == ids.Nil && !isShared {
		return true, nil
	}
	// Freely when the row is already this importer's, by the standing every door
	// judges with.
	held, err := importerHoldsActivityTx(ctx, tx, id, shared, isShared)
	if err != nil || held {
		return held, err
	}
	masked, err := eitherSideMaskedTx(ctx, tx, id, fields)
	if err != nil {
		return false, err
	}
	if masked {
		// The masked proof is an address the seat proved; a shared mailbox has
		// no proven addresses beyond its own, so masked mail never joins.
		if isShared {
			return false, nil
		}
		return maskedReplayIsProvenTx(ctx, tx, id, seat, carried)
	}
	return replayContentMatchesTx(ctx, tx, id, fields, carried)
}

// A seat may already hold the import. Retaining original context still needs
// the content comparison, independent of that seat's standing.
func replayContentMatchesTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, fields ActivityFields, carried []string) (bool, error) {
	var same bool
	args := []any{id, fields.Subject, fields.Body, carried}
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM activity a
			 WHERE a.id = $1
			   AND a.subject IS NOT DISTINCT FROM NULLIF($2, '')
			   AND a.body IS NOT DISTINCT FROM NULLIF($3, '')
			   AND `+storedFilesWereCarried(len(args))+`)`,
		args...).Scan(&same); err != nil {
		return false, fmt.Errorf("capture: comparing %s with the message it collided with: %w", id, err)
	}
	return same, nil
}

// mailboxWasARecipientTx answers whether one of the acting seat's own addresses
// is on this message — the evidence that their provider delivered it, rather
// than that they typed its Message-ID.
//
// The Delivered-To the receiving server wrote counts as much as a recipient
// line: mail to a list, a group address or a Bcc names none of the seat's
// addresses anywhere else, yet it reached their mailbox. Only the trusted
// position is read (connector.NormalizedRecord.DeliveredTo), which a sender
// cannot write.
//
// EXACT addresses only, never a declared domain. A seat declares a domain with
// no proof of control, so a domain arm here would let anybody claim a colleague's
// domain and then treat any message naming an address on it as delivered to
// them — which is the forgery this gate exists to refuse, taking the long way
// round. An exact address is different in kind: it is either the mailbox the
// provider attested at grant, or one the seat declared about themselves, and
// neither names a colleague.
func mailboxWasARecipientTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (bool, error) {
	self, err := ownerIdentitiesTx(ctx, tx)
	if err != nil {
		return false, err
	}
	if self.Empty() {
		return false, nil
	}
	if self.CoversAddressExactly(rec.DeliveredTo) {
		return true, nil
	}
	if slices.ContainsFunc(rec.Addresses, self.CoversAddressExactly) {
		return true, nil
	}
	return false, nil
}

func carriedChecksums(parts []connector.Part) []string {
	carried := make([]string, 0, len(parts))
	for _, part := range parts {
		sum := sha256.Sum256(part.Body)
		carried = append(carried, hex.EncodeToString(sum[:]))
	}
	return carried
}
