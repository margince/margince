// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The one writer of contact_profile_field, and the precedence rule it carries.
//
// Several passes fill this table — a mail signature, a site read, a human's
// acceptance of a research claim — and each writer's precedence decides whether
// its value claims an empty field, replaces the one there, or supersedes it.
//
// The rule is not "first wins" or "last wins". It is about WHO is writing:
//
//   - A DERIVED fill claims an unanswered field and never replaces one. A
//     scraped page is somebody else's description of this contact,
//     and it does not outrank an answer already on the record.
//   - A HUMAN'S ACCEPTANCE replaces what is there. Somebody read the claim, the
//     quote behind it and the document it came from, and chose it — that is the
//     one input to this table that has weighed the evidence, and a row it could
//     not replace would leave the reader looking at a value they had just
//     rejected (ADR-0096 D4).
//   - A DATED STATEMENT BY THE CONTACT replaces what is older than it. A mail
//     signature and a business card are the contact saying so themselves, on a
//     date; a contact who changed jobs last month is describing the record as
//     stale, and a fill that deferred to the older answer would keep a number
//     that no longer rings. What it replaced is kept on the row.
//
// So the argument below is the writer's authority, not the SQL verb.
//
// Recency is measured by OBSERVED date and never by write order. These passes
// read mail, which arrives late and is re-delivered, so a row written today may
// carry a two-year-old statement; comparing write times would let it win.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/textbounds"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// contactProfileFieldPrecedence is who is writing, and therefore what happens to a
// row that is already there.
type contactProfileFieldPrecedence int

const (
	// claimUnanswered is what a machine fill writes under: the evidence row is
	// an admission ticket, and one already issued for this field is the answer.
	claimUnanswered contactProfileFieldPrecedence = iota
	// replaceOnAcceptance is a human's decision, which outranks whatever a
	// pass put there.
	replaceOnAcceptance
	// replaceUnlessHumanHeld is an agent's acceptance. It outranks a pass, as its
	// user's would, and never a value a user wrote.
	replaceUnlessHumanHeld
	// supersedeOnNewerObservation is the contact's own dated statement, and it
	// replaces a row observed before it.
	supersedeOnNewerObservation
)

// conflictClause renders the precedence as the ON CONFLICT it means.
//
// The whole row is replaced on acceptance, confidence included. Replacing the
// value and keeping a confidence some earlier pass measured would leave the row
// saying a human's answer had been scored by a model that never saw it.
//
// The supersede clause keeps the replaced value in superseded_*, and fires only
// on a STRICTLY newer observation: equal dates leave the row alone, so two
// passes reading one mail cannot take turns overwriting each other. An identical
// value still advances observed_at — the row then says "still true as of now",
// which is what stops a late-arriving OLDER statement from winning afterwards.
//
// A phone row is keyed by its number, so a value that differs under the same
// key is the same number spelled differently, never a replacement. When the
// statement DID replace another number (replacing), the buffer it carries is
// the undo and wins over whatever the row held, and the date test is dropped:
// the number list has already decided this statement is the newer one, and a
// row it could not update would lose the replaced number for good.
func (p contactProfileFieldPrecedence) conflictClause(replacing bool) string {
	switch p {
	case replaceOnAcceptance:
		// The undo buffer is CLEARED, not carried. A human choosing this value
		// ends the question of what it replaced: offering the same undo again
		// afterwards would put back a value the record has just been told is
		// wrong, and offering it after a RESTORE would undo the undo.
		return acceptanceUpdate
	case replaceUnlessHumanHeld:
		return acceptanceUpdate + ` WHERE NOT starts_with(field_provenance.captured_by, '` + principal.HumanIDPrefix + `')`
	case supersedeOnNewerObservation:
		if replacing {
			return `DO UPDATE SET value = EXCLUDED.value,
			    evidence_snippet = EXCLUDED.evidence_snippet,
			    evidence_ref = EXCLUDED.evidence_ref,
			    confidence = EXCLUDED.confidence,
			    source = EXCLUDED.source,
			    captured_by = EXCLUDED.captured_by,
			    observed_at = EXCLUDED.observed_at,
			    superseded_value = EXCLUDED.superseded_value,
			    superseded_captured_by = EXCLUDED.superseded_captured_by,
			    superseded_observed_at = EXCLUDED.superseded_observed_at`
		}
		return `DO UPDATE SET value = EXCLUDED.value,
		    evidence_snippet = EXCLUDED.evidence_snippet,
		    evidence_ref = EXCLUDED.evidence_ref,
		    confidence = EXCLUDED.confidence,
		    source = EXCLUDED.source,
		    captured_by = EXCLUDED.captured_by,
		    observed_at = EXCLUDED.observed_at,
		    superseded_value = CASE
		        WHEN field_provenance.value_key = ''
		         AND field_provenance.value IS DISTINCT FROM EXCLUDED.value
		        THEN field_provenance.value
		        ELSE field_provenance.superseded_value END,
		    superseded_captured_by = CASE
		        WHEN field_provenance.value_key = ''
		         AND field_provenance.value IS DISTINCT FROM EXCLUDED.value
		        THEN field_provenance.captured_by
		        ELSE field_provenance.superseded_captured_by END,
		    superseded_observed_at = CASE
		        WHEN field_provenance.value_key = ''
		         AND field_provenance.value IS DISTINCT FROM EXCLUDED.value
		        THEN field_provenance.observed_at
		        ELSE field_provenance.superseded_observed_at END
		  WHERE EXCLUDED.observed_at > field_provenance.observed_at`
	case claimUnanswered:
	}
	return "DO NOTHING"
}

// acceptanceUpdate replaces the whole row for an accepted value.
const acceptanceUpdate = `DO UPDATE SET value = EXCLUDED.value,
		    evidence_snippet = EXCLUDED.evidence_snippet,
		    evidence_ref = EXCLUDED.evidence_ref,
		    confidence = EXCLUDED.confidence,
		    source = EXCLUDED.source,
		    captured_by = EXCLUDED.captured_by,
		    observed_at = EXCLUDED.observed_at,
		    superseded_value = NULL,
		    superseded_captured_by = NULL,
		    superseded_observed_at = NULL`

// contactProfileFieldRow is one evidence row: a fact about who this contact is, and
// what it was read from.
//
// Evidence and SourceRef are both NOT NULL on the table, so a claim that lost
// its quote or its source cannot be stored at all — that is what makes the
// evidence guarantee enforceable rather than promised, and no caller here may
// weaken it.
//
// Confidence is a pointer because most passes have none: a human's acceptance
// and a page read are not scored, and storing a 0 for "unscored" would read as
// "measured, and certainly wrong".
//
// ObservedAt is when the SOURCE stated the value — the mail's own date, the
// moment a card arrived — and not when this pass read it. Nil means "now",
// which is the honest answer for a page read or a human's acceptance: those
// state the value at the moment they are performed. The statement below
// defaults it in SQL so the transaction's own clock decides, rather than a
// wall-clock read taken somewhere up the call stack.
type contactProfileFieldRow struct {
	Field           string
	Value           string
	EvidenceSnippet string
	SourceRef       string
	Source          string
	CapturedBy      string
	Confidence      *float64
	ObservedAt      *time.Time
	// Superseded is the value this row replaces when it is not one of this
	// table's own — a title a human typed straight onto the contact, which
	// leaves no row here to read the old value from. Empty otherwise, and the
	// conflict clause then keeps what the row itself carried.
	Superseded string
	// Replaces is the value this row takes the place of within its field: the
	// older phone number of its country. That number's own row is removed and
	// its value, author and date become this row's superseded_*; a number
	// typed by hand has no row, and the number itself is the buffer. Either
	// way the undo names the number that was actually replaced and no other.
	Replaces string
}

// profileFieldValueKey is what tells two rows of one field apart.
//
// An email is a list keyed by the lowercased address. A phone is keyed by its
// E.164 form, the spelling contact_phone stores, so a restated number lands on
// its own row. Every other field keys on the empty string.
func profileFieldValueKey(field, value string) string {
	if field == fieldEmail {
		return strings.ToLower(strings.TrimSpace(value))
	}
	if field != fieldPhone {
		return ""
	}
	if parsed, err := values.ParsePhone(value); err == nil {
		return parsed.String()
	}
	return strings.TrimSpace(value)
}

// machineProfileField cuts a value and its evidence that a card, a signature or a
// page stated to what their columns hold. A researcher's claim is not cut: it is
// refused past the limit, so the user who typed it can shorten it.
func machineProfileField(value, evidence string) (string, string) {
	return textbounds.Fit("public.field_provenance.value", value),
		textbounds.Fit("public.field_provenance.evidence_snippet", evidence)
}

// writeContactProfileField writes one evidence row through writeProfileFieldRow,
// and fills the contact's empty LinkedIn slot from a landed linkedin row.
func writeContactProfileField(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, row contactProfileFieldRow, precedence contactProfileFieldPrecedence) (bool, error) {
	landed, err := writeProfileFieldRow(ctx, tx, contactID, row, precedence)
	if err != nil || !landed || row.Field != fieldLinkedin {
		return landed, err
	}
	if err := fillEmptyLinkedinSlot(ctx, tx, contactID, row.Value); err != nil {
		return false, err
	}
	return true, nil
}

// writeProfileFieldRow writes one evidence row and reports whether it landed.
//
// false carries two meanings and the callers separate them: the field was
// already answered and this writer defers to it, OR the subject went while this
// transaction was deciding. The second is the rarer one and the lock below is
// what makes it reliable; a caller that must tell them apart re-reads, and
// researchclaim.go says why it turns either into a refusal.
//
// The subject is HELD before the row lands, not merely probed by the entry
// point. contact_profile_field is a declared PII table and Art. 17 erasure clears
// its rows while stamping the contact archived, so a fill decided before that
// commit and applied after it would put the erased subject's details straight
// back — in the window between two statements, not over the hours an entry gate
// closes.
//
// Through auth.LockSubjectLive. This used to carry its own `SELECT … FOR UPDATE`
// inside the INSERT and was the only statement in the tree that did, which is
// one writer of the invariant too many.
//
// Locking CONTACT and not the field row: the field row may not exist yet, and
// what has to be serialized is the subject's liveness. Every caller that goes
// on to write a contact COLUMN takes the same row next, so the order is
// contact-then-contact and no new deadlock edge is introduced.
func writeProfileFieldRow(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, row contactProfileFieldRow, precedence contactProfileFieldPrecedence) (bool, error) {
	if err := auth.LockSubjectLive(ctx, tx, contactKey, contactID.UUID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			// Not an error to THIS writer, whose whole contract is to report
			// whether the row landed. "The subject went" is one more reason it
			// did not, and the callers refuse an archived subject at their own
			// door — reaching here means it went inside the window, where
			// landed=false is the honest answer rather than a swallowed
			// refusal.
			return false, nil
		}
		return false, err
	}
	if err := moveLegacyEvidence(ctx, tx, entityContact, contactID.UUID); err != nil {
		return false, err
	}
	valueKey := profileFieldValueKey(row.Field, row.Value)
	replaces := ""
	if row.Replaces != "" {
		replaces = profileFieldValueKey(row.Field, row.Replaces)
	}
	tag, err := tx.Exec(ctx, `
		WITH replaced AS (
		    DELETE FROM field_provenance
		     WHERE object_type = 'contact' AND object_id = $1::uuid AND field_name = $2::text
		       AND value IS NOT NULL
		       AND $12::text <> '' AND value_key = $12::text AND value_key <> $11::text
		    RETURNING value, captured_by, observed_at)
		INSERT INTO field_provenance
		  (object_type, object_id, field_name, value_key, value, evidence_snippet, evidence_ref, confidence, source,
		   captured_by, observed_at, superseded_value, superseded_captured_by, superseded_observed_at)
		SELECT 'contact', $1::uuid, $2::text, $11::text, $3::text, $4::text, $5::text, $6::numeric, $7::text,
		       $8::text, COALESCE($9::timestamptz, now()),
		       COALESCE(r.value, NULLIF($10::text, ''), NULLIF($12::text, '')), r.captured_by, r.observed_at
		  FROM (SELECT 1) AS one LEFT JOIN replaced r ON true
		ON CONFLICT (object_type, object_id, field_name, value_key) WHERE value IS NOT NULL `+
		precedence.conflictClause(replaces != ""),
		contactID, row.Field, row.Value, row.EvidenceSnippet, row.SourceRef,
		row.Confidence, row.Source, row.CapturedBy, row.ObservedAt, row.Superseded,
		valueKey, replaces)
	if err != nil {
		return false, fmt.Errorf("contacts: profile field evidence row (%s): %w", row.Field, err)
	}
	return tag.RowsAffected() > 0, nil
}

// fillEmptyLinkedinSlot carries a landed linkedin evidence row into the social
// slot that the contact rail, provider resolver and SAR export read.
//
// Additive only: a handle already on the record is somebody's statement, and a
// machine fill is no grounds to replace it. A non-LinkedIn value stays evidence.
func fillEmptyLinkedinSlot(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, value string) error {
	if !isLinkedinURL(value) {
		return nil
	}
	// The slot is compared verbatim elsewhere, so it stores the dedupe key's
	// spelling. The evidence row keeps the verbatim claim either way.
	normalized, err := NormalizeContactLinkedInURL(value)
	if err != nil {
		//nolint:nilerr // a value the normalizer refuses is a skipped fill, not a fault
		return nil
	}
	value = normalized
	// Probed here, not inherited, so a future caller cannot reach the slot
	// ungated. An unwritable subject skips the fill; the evidence row stands.
	if err := auth.HoldWritableLive(ctx, tx, contactKey, contactID.UUID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		return err
	}
	_, landed, err := insertSocialHandle(ctx, tx, contactID.UUID, SocialLinkedIn, value)
	if err != nil || !landed {
		return err
	}
	if err := touchContact(ctx, tx, contactID.UUID); err != nil {
		return err
	}
	// The caller's audit row covers the evidence write only, so the fill
	// records its own.
	return auditLinkedInHandleGained(ctx, tx, contactID.UUID)
}

// droppedSupport is one row that lost a narrowed mail's support, and whether
// that left the employer's street with no mail vouching for it.
type droppedSupport struct {
	ContactID  ids.ContactID
	Value      string
	StreetLost bool
}

// dropProfileFieldSupportTx removes sourceRef from every signature row it
// supports, moving a row still supported elsewhere onto that mail.
func dropProfileFieldSupportTx(ctx context.Context, tx pgx.Tx, sourceRef string) ([]droppedSupport, error) {
	if err := moveLegacySubjectsOf(ctx, tx, entityContact, `SELECT DISTINCT contact_id
		  FROM contact_profile_field_legacy WHERE signature_support ? $1::text AND source = $2`,
		sourceRef, enrichSource); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `WITH dropped AS (
		  SELECT f.id, f.signature_support - $1::text AS rest,
		         coalesce((f.signature_support -> $1::text ->> 'street')::boolean, false) AS backed_street
		    FROM field_provenance f
		   WHERE f.object_type = 'contact' AND f.value IS NOT NULL
		     AND f.signature_support ? $1::text AND f.source = $2 FOR UPDATE),
		 next AS (
		  SELECT d.id, d.rest, d.backed_street, (SELECT min(k) FROM jsonb_object_keys(d.rest) k) AS ref FROM dropped d)
		UPDATE field_provenance f
		   SET signature_support = n.rest,
		       evidence_ref = CASE WHEN f.evidence_ref = $1 AND n.ref IS NOT NULL THEN n.ref ELSE f.evidence_ref END,
		       evidence_snippet = CASE WHEN f.evidence_ref = $1 AND n.ref IS NOT NULL
		                               THEN n.rest -> n.ref ->> 'snippet' ELSE f.evidence_snippet END
		  FROM next n
		 WHERE f.id = n.id
		RETURNING f.object_id, f.value, f.field_name = $3 AND n.backed_street AND n.ref IS NOT NULL
		   AND NOT EXISTS (SELECT 1 FROM jsonb_each(n.rest) e WHERE (e.value ->> 'street')::boolean)`,
		sourceRef, enrichSource, fieldAddress)
	if err != nil {
		return nil, fmt.Errorf("contacts: dropping a narrowed mail's signature support: %w", err)
	}
	lost, err := pgx.CollectRows(rows, pgx.RowToStructByPos[droppedSupport])
	if err != nil {
		return nil, fmt.Errorf("contacts: dropping a narrowed mail's signature support: %w", err)
	}
	return lost, nil
}

// addSignatureSupportTx records that sourceRef states the value of one
// signature evidence row, and reports whether such a row holds it.
func addSignatureSupportTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, field, valueKey, value, sourceRef, snippet string) (bool, error) {
	if err := moveLegacyEvidence(ctx, tx, entityContact, contactID.UUID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE field_provenance
		   SET signature_support = signature_support || jsonb_build_object($5::text,
		       jsonb_build_object('snippet', $6::text,
		         'street', coalesce((signature_support -> $5::text ->> 'street')::boolean, false)))
		 WHERE object_type = 'contact' AND object_id = $1 AND field_name = $2 AND value_key = $3
		   AND value = $4 AND source = $7`,
		contactID, field, valueKey, value, sourceRef, snippet, enrichSource)
	if err != nil {
		return false, fmt.Errorf("contacts: recording the mail that states a signature's %s: %w", field, err)
	}
	return tag.RowsAffected() > 0, nil
}

// markStreetSupportTx records that sourceRef also vouched for the employer's
// street the contact's address row states.
func markStreetSupportTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, sourceRef string) error {
	if err := moveLegacyEvidence(ctx, tx, entityContact, contactID.UUID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE field_provenance
		   SET signature_support = jsonb_set(signature_support, ARRAY[$2::text, 'street'], 'true'::jsonb)
		 WHERE object_type = 'contact' AND object_id = $1 AND field_name = $3 AND source = $4
		   AND signature_support ? $2::text`,
		contactID, sourceRef, fieldAddress, enrichSource); err != nil {
		return fmt.Errorf("contacts: recording the mail that states an employer's street: %w", err)
	}
	return nil
}

func rekeySignaturePhone(ctx context.Context, tx pgx.Tx, contact ids.ContactID, old, corrected string) error {
	args := pgx.StrictNamedArgs{contactKey: contact, "correct": corrected, "wrong": old}
	if _, err := tx.Exec(ctx, `DELETE FROM field_provenance f WHERE object_type='contact' AND object_id=@contact AND field_name='phone' AND value_key=@wrong
 AND EXISTS (SELECT 1 FROM field_provenance other WHERE other.object_type=f.object_type AND other.object_id=f.object_id AND other.field_name=f.field_name AND other.value_key=@correct AND other.value IS NOT NULL)`, args); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE field_provenance SET value=@correct,value_key=@correct WHERE object_type='contact' AND object_id=@contact AND field_name='phone' AND value_key=@wrong AND value IS NOT NULL`, args)
	return err
}
