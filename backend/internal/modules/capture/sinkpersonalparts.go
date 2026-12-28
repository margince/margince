// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// What a withholding message's files are allowed to leave behind: a private
// thread's, and a copied-only message's.
//
// The read boundary already keeps a colleague out of personal mail, and
// erasure reaches the bytes. This is minimisation rather than correctness: not
// storing a payslip, a medical letter or a school form is strictly better than
// storing it and being able to delete it later, and a thread the classifier
// has already judged private is exactly the case where the product knows it
// does not want the file.
//
// Two verdicts make a message private: the thread's, and this seat's verdict
// that the SENDER is a personal correspondent. Either one keeps the files out
// of the object store and out of raw_capture, because a copy in the stored
// original is the same file kept somewhere else.
//
// The owner keeps the file LIST: each withheld file is recorded by name, size
// and type on a row with no bytes behind it (FileKeeper.RecordWithheld), so
// "where are my attachments" has an answer on the message itself.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/partslim"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// withheldPersonalParts is the breadcrumb a stripped message leaves, in the
// same vocabulary a bounded one uses.
const withheldPersonalParts = "capture_personal_parts_withheld"

// verdictPersonalSender is the breadcrumb's verdict when the sender lane, not
// the thread, made the message private.
const verdictPersonalSender = "personal_sender"

// messageIsPrivateTx answers "does this message keep its files", asked fresh.
func messageIsPrivateTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (bool, string, error) {
	decided, err := decideMessagePrivacyTx(ctx, tx, rec, fields)
	return decided.private, decided.verdict, err
}

// capturedMessageIsPrivateTx is messageIsPrivateTx for a new message's readers:
// the stored original, its files and its filing take the capture's one answer.
func capturedMessageIsPrivateTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (bool, string, error) {
	if decided, ok := decidedPrivacy(ctx, rec); ok {
		return decided.private, decided.verdict, nil
	}
	return messageIsPrivateTx(ctx, tx, rec, fields)
}

// messagePrivacy is the privacy answer for one record, with the thread's half
// kept apart for the ladder, which asks only that half.
type messagePrivacy struct {
	key           connector.NaturalKey
	threadPrivate bool
	private       bool
	verdict       string
}

type messagePrivacyKey struct{}

func decideMessagePrivacyTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (messagePrivacy, error) {
	decided := messagePrivacy{key: rec.NaturalKey}
	var err error
	decided.threadPrivate, decided.verdict, err = threadIsPrivateTx(ctx, tx, rec)
	if err != nil || decided.threadPrivate {
		decided.private = decided.threadPrivate
		return decided, err
	}
	personal, err := senderIsPersonalTx(ctx, tx, rec, fields)
	if err != nil || !personal {
		return decided, err
	}
	decided.private, decided.verdict = true, verdictPersonalSender
	return decided, nil
}

// withMessagePrivacyTx decides rec's privacy once and carries it on ctx, so the
// stored original, the files and the filing take one answer. The capture writes
// only pending verdicts after this, and only the verdict engine settles one private.
func withMessagePrivacyTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (context.Context, error) {
	decided, err := decideMessagePrivacyTx(ctx, tx, rec, fields)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, messagePrivacyKey{}, decided), nil
}

// decidedPrivacy is the answer carried for this record. A record under another
// key, such as the seat-scoped copy of a collided message, asks for itself.
func decidedPrivacy(ctx context.Context, rec connector.NormalizedRecord) (messagePrivacy, bool) {
	decided, ok := ctx.Value(messagePrivacyKey{}).(messagePrivacy)
	return decided, ok && decided.key == rec.NaturalKey
}

// capturedThreadIsPrivateTx is threadIsPrivateTx, answered from the capture's
// own decision when it carries one for rec.
func capturedThreadIsPrivateTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (bool, error) {
	if decided, ok := decidedPrivacy(ctx, rec); ok {
		return decided.threadPrivate, nil
	}
	private, _, err := threadIsPrivateTx(ctx, tx, rec)
	return private, err
}

// storedMessageIsPrivateTx is messageIsPrivateTx for a message already stored,
// judged for one seat that imported it. The repair and the retraction ask it.
func storedMessageIsPrivateTx(ctx context.Context, tx pgx.Tx, activity ids.ActivityID, seat ids.UUID) (bool, error) {
	var threadKey, sender, kind, direction string
	var attested, authenticated bool
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(thread_key, ''), coalesce(counterparty_email, ''), kind, coalesce(direction, ''),
		       counterparty_outbound_attested, coalesce(inbound_sender_authenticated, false)
		  FROM activity WHERE id = $1 AND restricted_at IS NULL`, activity).Scan(&threadKey, &sender, &kind, &direction, &attested, &authenticated); err != nil {
		if err == pgx.ErrNoRows {
			return true, nil
		}
		return false, fmt.Errorf("capture: reading a stored message to judge its privacy: %w", err)
	}
	private, _, err := threadIsPrivateForTx(ctx, tx, seat, threadKey, sender)
	if err != nil || private {
		return private, err
	}
	if kind == ChatMessageKind {
		return chatBurstIsPrivateTx(ctx, tx, activity, seat)
	}
	if kind != kindEmail || direction != connector.DirectionInbound || attested {
		return false, nil
	}
	return senderIsPersonalForTx(ctx, tx, seat, sender, IsGoogleMeetingMail(sender, authenticated))
}

// senderIsPersonalTx reports whether this seat's settled verdict judged the
// sender a personal correspondent, and still reaches mail arriving now.
//
// It asks the sender-scoped half of PersonalPurgeScope (purgepersonal.go): the
// seat's own verdict, inbound mail only, inside noiseVerdictReach, and no
// `business` override. It also refuses an address a correspondence contact
// holds. Unlike the purge it acts at once, so no window is left to correct a
// forged verdict. The purge's other
// clauses are about a stored row — a hold, a contact filing — and no row exists
// yet. Spelled here rather than shared because that scope is a SQL fragment
// over a stored activity `a`, and this message is not one.
func senderIsPersonalTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields,
) (bool, error) {
	if original := fields.forwardedFrom; original != nil {
		return senderIsPersonalForTx(ctx, tx, actorUserID(ctx), original.From, false)
	}
	if fields.Kind != kindEmail || fields.Direction != connector.DirectionInbound || rec.Counterparty.SentByOwner() {
		return false, nil
	}
	return senderIsPersonalForTx(ctx, tx, actorUserID(ctx), rec.Counterparty.Email, recordIsGoogleMeetingMail(rec, fields))
}

// senderIsPersonalForTx is senderIsPersonalTx for one seat and the sender of
// an inbound mail, so a stored message is judged by the same rule.
func senderIsPersonalForTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, sender string, meetingMail bool) (bool, error) {
	address := normalizeEmail(sender)
	if seat == ids.Nil || address == "" {
		return false, nil
	}
	// Locked, through the reader the verdict engine uses: a `business` override
	// committing while this message is captured must win, not lose its files.
	override, err := OverrideForTx(ctx, tx, seat, address)
	if err != nil || override == OverrideBusiness {
		return false, err
	}
	// The From header is unauthenticated, so a forged message can earn an
	// address a personal verdict. A contact the workspace corresponds with at
	// that address outranks it, as it does for noiseMailScope. So does
	// authenticated Google meeting mail, unless the seat itself chose personal.
	// A reply to the address does not, as in PersonalPurgeScope.
	var personal bool
	if err := tx.QueryRow(ctx, `SELECT `+personalSenderSQL()+` FROM (SELECT @seat::uuid owner_id,@address::text sender,@meeting::boolean meeting) m`, pgx.StrictNamedArgs{seatMissing: seat, fieldAddress: address, "meeting": meetingMail, "noise": PendingStatusNoise, "personal": KindPersonal}).Scan(&personal); err != nil {
		return false, fmt.Errorf("capture: reading whether this sender is a personal correspondent: %w", err)
	}
	return personal, nil
}

// storeOriginalTx writes the record's original to raw_capture and stamps the
// stored row back onto the record, so the activity can name the original it was
// read from. Raw capture is append-once, so a private message's files leave the
// original here, before its only write.
func storeOriginalTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord) (connector.NormalizedRecord, error) {
	rec, err := withholdOriginalPartsTx(ctx, tx, rec)
	if err != nil {
		return rec, err
	}
	stored, err := storeRawCapture(ctx, tx, rec)
	if err != nil {
		return rec, err
	}
	rec.StoredOriginal = stored
	return rec, nil
}

// withholdOriginalPartsTx is the record raw_capture should store: a withholding
// message's original without its attachment bytes, anything else unchanged.
//
// Both reasons strip the original, not just the rows. Bytes left here would
// keep a copy of the file whose row says it has none, and a restore would hand
// it back.
func withholdOriginalPartsTx(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord,
) (connector.NormalizedRecord, error) {
	fields, ok := rec.Fields.(ActivityFields)
	if !ok {
		return rec, nil
	}
	private, _, err := capturedMessageIsPrivateTx(ctx, tx, rec, fields)
	if err != nil {
		return rec, err
	}
	if !private {
		copied, err := copiedOnlyTx(ctx, tx, fields)
		if err != nil || !copied {
			return rec, err
		}
	}
	return withholdRawParts(rec), nil
}

// withholdRawParts takes a withholding message's attachment bytes out of the
// original raw_capture is about to store. Both reasons reach it. The parts themselves stay on the
// record until finishNewActivity strips them and leaves the breadcrumb.
func withholdRawParts(rec connector.NormalizedRecord) connector.NormalizedRecord {
	if len(rec.Raw) == 0 || (len(rec.Parts) == 0 && len(rec.PartDrops) == 0) {
		return rec
	}
	// A file the bounds refused is in no part to splice, yet still in the
	// original, so only its headers are kept.
	if len(rec.PartDrops) > 0 {
		rec.Raw = partslim.HeadersOnly(rec.Raw)
		return rec
	}
	parts := make([]partslim.WithheldPart, 0, len(rec.Parts))
	for _, part := range rec.Parts {
		parts = append(parts, partslim.WithheldPart{Ordinal: part.Ordinal, Body: part.Body})
	}
	rec.Raw, _ = partslim.WithholdParts(rec.Raw, parts)
	return rec
}

// fieldVerdict names WHICH act made the thread private: the classifier's
// reading, or the seat's own hand.
const fieldVerdict = "verdict"

// stripParts takes a withholding message's files off the record and returns
// them for naming on rows without bytes. Removed rather than emptied: staging
// writes every body, so an emptied part would store a zero-length object.
func stripParts(rec connector.NormalizedRecord) (connector.NormalizedRecord, []connector.Part) {
	taken := rec.Parts
	rec.Parts = nil
	return rec, taken
}

// personalPartsWithheld records that a thread's files were kept out, once per
// message and with no filename, type or size in it.
//
// A sender controls all three, and system_log is operational: the count is
// ours, the names are theirs.
//
// The VERDICT rides along because the two ways a thread becomes private are
// different acts. `held` is the classifier's reading, which somebody may
// disagree with; `held_by_owner` is the seat saying so by hand, which nobody
// overrules. A breadcrumb that credited the classifier for both would misstate
// half of them, and the half it misstates is the one where a human decided.
func (s *Sink) personalPartsWithheld(
	ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, count int, verdict string,
) error {
	if count == 0 {
		return nil
	}
	return s.logBreadcrumbTx(ctx, tx, withheldPersonalParts, rec,
		"this thread is private",
		map[string]any{fieldDroppedParts: count, fieldVerdict: verdict})
}

func personalSenderSQL() string {
	return `EXISTS (
		  SELECT 1 FROM capture_pending_counterparty p
		   WHERE p.owner_id = m.owner_id AND p.email = m.sender
		     AND p.status = @noise AND p.kind = @personal
		     AND ` + latestResolvedSenderVerdict("p") + `
		     AND (p.resolved_by_owner OR NOT m.meeting)
		     AND now() <= p.resolved_at + ` + quoteInterval(noiseVerdictReach) + `
		     AND NOT EXISTS (
		       SELECT 1 FROM contact_email pe JOIN contact pr ON pr.id = pe.contact_id
		        WHERE pe.email = m.sender AND pr.archived_at IS NULL AND pe.archived_at IS NULL
		          AND pe.from_correspondence))`
}
