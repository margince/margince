// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Putting back the value a newer statement replaced.
//
// The undo half of recency. A signature or a card stating something newer
// replaces what the record holds and keeps the replaced value on the row, and
// this is what turns that buffer into an action a reader can take.
//
// The test is "is this still ours", asked of the record AS IT IS NOW rather
// than of the history — the same test providerclaimrevert.go makes, for the
// same reason. A restore that reached past a value somebody has since typed
// would undo their answer in order to undo the machine's, which is the one
// thing an undo must not do.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// restoredEvidence is the receipt a restored value carries: the value itself,
// and who had set it before it was replaced.
//
// The evidence column is NOT NULL and means "the text this value was read
// from". A restore reads it from the record's own history rather than from a
// signature or a page, so that is what it says — a quote borrowed from the
// replacement would be a receipt for the wrong value.
func restoredEvidence(value string, original *string) string {
	if original != nil && *original != "" {
		return fmt.Sprintf("Restored %q, set by %s before a later statement replaced it.", value, *original)
	}
	return fmt.Sprintf("Restored %q, replaced by a later statement.", value)
}

// restoreSource marks a value a human put back, distinct from the pass that
// wrote over it: the row must not go on claiming it was read from a signature.
const restoreSource = "human_restore"

// RestoreProfileField puts back the value a newer statement replaced.
//
// Refuses rather than reaching: ErrNotFound when the field holds nothing to
// restore, ErrConflict when the record has moved on since the replacement.
// Those are different answers on purpose — "there was no undo to make" and
// "there was, but somebody has answered since" send a reader to different
// places.
//
// valueKey names the row for a field that holds several, which is a phone: one
// row per number, each with its own undo. Empty is enough while only one row of
// the field has something to restore, and a validation refusal (422) when
// several do, because guessing would bring back a number the reader was not
// looking at.
func (s *Store) RestoreProfileField(ctx context.Context, contactID ids.ContactID, field, valueKey string) error {
	if err := auth.Require(ctx, entityContact, principal.ActionUpdate); err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		// The subject first, and writable: an undo is a write to the contact's
		// own record, and the eraser takes this row before what hangs off it.
		if err := auth.HoldWritableLive(ctx, tx, entityContact, contactID.UUID); err != nil {
			return err
		}
		undo, err := readUndo(ctx, tx, contactID, field, valueKey)
		if err != nil {
			return err
		}
		current, superseded, supersededBy, sourceRef := undo.current, undo.superseded, undo.supersededBy, undo.sourceRef

		// Is this still ours? The column carries the display value for a
		// mirrored field, so it has to agree too — a title somebody retyped
		// leaves the sidecar untouched, and restoring on the sidecar alone
		// would put the old value back under their answer.
		if err := refuseIfCorrected(ctx, tx, contactID, field); err != nil {
			return err
		}

		// The comparison is IN the statement, not before it: reading the column
		// and then writing it leaves a window in which somebody types their own
		// answer and this overwrites it. RowsAffected is the CAS — zero means
		// the column no longer holds what was written, so the undo is refused.
		column, mirrored := observedFieldColumn(field)
		if mirrored {
			tag, err := tx.Exec(ctx,
				`UPDATE contact SET `+column+` = $2
				  WHERE id = $1 AND archived_at IS NULL AND `+column+` = $3`,
				contactID, superseded, current)
			if err != nil {
				return fmt.Errorf("contacts: restoring the displayed %s: %w", field, err)
			}
			if tag.RowsAffected() == 0 {
				return apperrors.ErrConflict
			}
		}
		if field == fieldPhone {
			if err := restoreSupersededPhone(ctx, tx, contactID, current, superseded); err != nil {
				return err
			}
			// The replacement's evidence goes with its number. The row below
			// is keyed by the number being brought back, so leaving this one
			// would go on presenting a retired number as current.
			if _, err := tx.Exec(ctx, `
				DELETE FROM field_provenance
				 WHERE object_type = 'contact' AND object_id = $1 AND field_name = $2 AND value_key = $3
				   AND value IS NOT NULL`,
				contactID, field, undo.valueKey); err != nil {
				return fmt.Errorf("contacts: withdrawing the replaced number's evidence: %w", err)
			}
		}

		// Through the one writer, under the precedence a restore IS: a human
		// choosing this value over the one that replaced it. Its clause also
		// clears the undo buffer, which is what stops the same undo being
		// offered a second time and undoing itself.
		// The evidence is REPLACED, not inherited. The snippet on the row
		// belongs to the value being undone — restoring "CFO" while keeping
		// the card's "VP Finance" quote would print a receipt for a value the
		// record no longer holds, and this table's whole promise is that a
		// value can be shown the text it was read from. The same for
		// confidence: nothing measured the restored value, and a score carried
		// over from the replacement would say a model had.
		landed, err := writeContactProfileField(ctx, tx, contactID, contactProfileFieldRow{
			Field: field, Value: superseded,
			EvidenceSnippet: restoredEvidence(superseded, supersededBy),
			// The ref is REPLACED for the same reason the evidence just above
			// it is: the row no longer came from what that ref names. Carrying
			// it made a restored value indistinguishable from the enrichment it
			// replaced, and anything keyed on the ref then acted on a human's
			// decision as though a machine had made it — the audience
			// retraction did exactly that, and deleted the restore.
			SourceRef: restoreSource + ":" + sourceRef,
			// captured_by is the authenticated restorer, like every other
			// mutation's. Who ORIGINALLY said this is a fact about the past and
			// belongs in the evidence line, not in the provenance stamp of a
			// row this contact just wrote.
			Source: restoreSource, CapturedBy: by,
		}, replaceOnAcceptance)
		if err != nil {
			return err
		}
		if !landed {
			// The subject went inside the window the writer serializes.
			return apperrors.ErrNotFound
		}

		// The write shape. Named, not quoted, on both sides: audit_log is
		// append-only and outlives the erasure that clears the record, and this
		// field can be a phone number or a postal address.
		auditID, err := storekit.AuditWithEvidence(ctx, tx, "update", entityContact, contactID.UUID,
			map[string]any{field: nil}, map[string]any{field: "restored"},
			map[string]any{auditKeySource: restoreSource, auditKeyFields: []string{field}})
		if err != nil {
			return err
		}
		return storekit.EmitEvent(ctx, tx, auditID, contactID.UUID, eventsapi.PublicEventContactUpdated{
			ChangedFields: map[string]any{auditKeyFields: []string{field}, auditKeySource: restoreSource},
		})
	})
}

// profileFieldUndo is the row a restore acts on.
type profileFieldUndo struct {
	current, valueKey, superseded, sourceRef string
	supersededBy                             *string
}

// readUndo reads and locks the one row of a field that has something to
// restore, refusing when there is none or when the caller left open which of
// several it means.
//
// FOR UPDATE: the row is held from the moment it is read until the restore
// lands, so a statement arriving mid-undo cannot slip between the "is this
// still ours" test and the write it authorises.
func readUndo(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, field, valueKey string) (profileFieldUndo, error) {
	if err := moveLegacyEvidence(ctx, tx, entityContact, contactID.UUID); err != nil {
		return profileFieldUndo{}, err
	}
	rows, err := tx.Query(ctx, `
		SELECT value, value_key, superseded_value, superseded_captured_by, evidence_ref
		  FROM field_provenance
		 WHERE object_type = 'contact' AND object_id = $1 AND field_name = $2 AND value IS NOT NULL
		   AND superseded_value IS NOT NULL
		   AND ($3 = '' OR value_key = $3)
		 ORDER BY value_key
		 LIMIT 2
		 FOR UPDATE`,
		contactID, field, profileFieldValueKey(field, valueKey))
	if err != nil {
		return profileFieldUndo{}, fmt.Errorf("contacts: reading the field to restore: %w", err)
	}
	var found []profileFieldUndo
	for rows.Next() {
		var u profileFieldUndo
		if err := rows.Scan(&u.current, &u.valueKey, &u.superseded, &u.supersededBy, &u.sourceRef); err != nil {
			rows.Close()
			return profileFieldUndo{}, fmt.Errorf("contacts: reading the field to restore: %w", err)
		}
		found = append(found, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return profileFieldUndo{}, fmt.Errorf("contacts: reading the field to restore: %w", err)
	}
	switch len(found) {
	case 0:
		// Either the field was never replaced or it never existed. One answer
		// for both, deliberately: telling them apart would report whether a
		// contact this caller may not read carries a particular field.
		return profileFieldUndo{}, apperrors.ErrNotFound
	case 1:
		return found[0], nil
	}
	return profileFieldUndo{}, &values.ParseError{
		Field: "value_key", Code: "value_key_required",
		Message: "several numbers of this field can be restored; name the one to restore by its value_key",
	}
}

// RestoreContactProfileField implements POST /contacts/{id}/profile-fields/{field}/restore.
func (h Handlers) RestoreContactProfileField(w http.ResponseWriter, r *http.Request, id commonapi.Id, field commonapi.ContactProfileFieldKey, params contactsapi.RestoreContactProfileFieldParams) {
	// No body. The field's own read overlays a human's verdict onto the stored
	// value (contact360's readProfileFields), and answering with the row this
	// write just made would serve the value UNDER that overlay — the one
	// surface a reader would trust most, showing a claim they may already have
	// overridden. The page re-reads through the door that consults the ledger.
	valueKey := ""
	if params.ValueKey != nil {
		valueKey = *params.ValueKey
	}
	if err := h.store.RestoreProfileField(r.Context(),
		ids.From[ids.ContactKind](ids.UUID(id)), string(field), valueKey); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// restoreSupersededPhone brings back the number a newer statement replaced.
//
// A phone is a LIST, so the sidecar row the restore rewrites is only the
// EVIDENCE line: leaving it there would tell a reader their old number was
// back while the record still held the replacement, and they would find out by
// dialling. The row itself has to move.
//
// Identity, not value: contact_phone.superseded_phone_id records exactly which
// row a number replaced, because the table permits several live numbers of one
// type and "unarchive the old one" names none of them.
//
// Both writes are CAS. The replacement is retired only while it is still live
// and still ours to retire, and the old row is revived only while it is still
// archived — a number somebody re-added by hand in the meantime is theirs, and
// reviving a second copy of it would leave the contact holding one number twice.
func restoreSupersededPhone(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, replacement, want string) error {
	parsed, err := values.ParsePhone(want)
	if err != nil {
		return apperrors.ErrConflict
	}
	normalized := parsed.String()
	replacing, err := values.ParsePhone(replacement)
	if err != nil {
		return apperrors.ErrConflict
	}

	var replacementID, supersededID ids.UUID
	// was.contact_id is checked, not assumed from the join. A merge re-homes only
	// LIVE phone rows, so a replacement can move to the survivor while the
	// archived row it superseded stays behind on the merged-away contact —
	// following the pointer alone would then archive the survivor's number and
	// revive one belonging to somebody else. The partial unique index cannot
	// catch that, because the two rows carry different contact_ids.
	//
	// NOT EXISTS for the number itself, for the other half of the same gap: a
	// merge can leave the survivor already holding a live copy of the number
	// being revived, and nothing on this table forbids one contact holding one
	// number twice.
	if err := tx.QueryRow(ctx, `
		SELECT live.id, live.superseded_phone_id
		  FROM contact_phone live
		  JOIN contact_phone was ON was.id = live.superseded_phone_id
		 WHERE live.contact_id = @contact AND live.phone = @replacement AND live.archived_at IS NULL
		   AND live.superseded_phone_id IS NOT NULL
		   AND was.contact_id = @contact
		   AND was.phone = @old AND was.archived_at IS NOT NULL
		   AND NOT EXISTS (
			SELECT 1 FROM contact_phone dup
			 WHERE dup.contact_id = @contact AND dup.phone = @old
			   AND dup.archived_at IS NULL)
		 ORDER BY live.observed_at DESC
		 LIMIT 1
		 FOR UPDATE OF live`,
		pgx.StrictNamedArgs{entityContact: contactID, "old": normalized, "replacement": replacing.String()}).Scan(&replacementID, &supersededID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// A stale undo must not delete a live replacement's evidence.
			return apperrors.ErrConflict
		}
		return fmt.Errorf("contacts: looking for the number to bring back: %w", err)
	}

	// The replacement first. Retiring it before the old row is revived is what
	// keeps the primary slot free. The partial unique index permits one live
	// primary per contact, and reviving first would collide with it.
	tag, err := tx.Exec(ctx, `
		UPDATE contact_phone SET archived_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, replacementID)
	if err != nil {
		return fmt.Errorf("contacts: retiring the replacing number: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperrors.ErrConflict
	}
	if err := touchChildSetParent(ctx, tx, entityContact, contactID.UUID); err != nil {
		return err
	}
	revived, err := revivePhoneTx(ctx, tx, contactID, supersededID)
	if err != nil {
		return err
	}
	if !revived {
		// The row stopped being ours to revive between the read and here. The
		// replacement is already retired, so refusing leaves the contact one
		// number short — but the alternative is reviving nothing while
		// reporting success, and a caller told 204 would never look again.
		return apperrors.ErrConflict
	}
	return nil
}

// refuseIfCorrected blocks an undo over a field a human has ruled on.
//
// A correction is recorded in the ai_feedback ledger and touches neither the
// column nor the profile-field row, so the CAS the caller makes cannot see one.
// Restoring over it would put back a value the reader looked at and rejected —
// and would move the row's updated_at, which is the date their verdict is
// judged against, retiring the correction as well as overruling it.
//
// Matched on the ledger's own key, which is a HASH of the claim path: spelling
// the path here rather than taking the hash apart is what keeps the two sides
// agreeing, and a mismatch would fail by matching nothing rather than by
// failing. TestTheRestoreMatchesTheLedgersOwnClaimKey holds them together.
func refuseIfCorrected(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, field string) error {
	corrected, err := correctedProfileFieldNames(ctx, tx, contactID, []string{field})
	if err != nil {
		return err
	}
	if corrected[field] {
		return apperrors.ErrConflict
	}
	return nil
}

// revivePhoneTx brings back one archived number of this contact, and reports
// whether it did. A number the contact holds live again already is not revived
// a second time: nothing on the table forbids one contact holding it twice. It
// comes back primary only while the contact has no live primary number, which the
// partial unique index permits once.
func revivePhoneTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, phoneID ids.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE contact_phone was SET archived_at = NULL,
		       is_primary = was.is_primary AND NOT EXISTS (
			SELECT 1 FROM contact_phone p
			 WHERE p.contact_id = $2 AND p.is_primary
			   AND p.archived_at IS NULL)
		 WHERE was.id = $1 AND was.archived_at IS NOT NULL AND was.contact_id = $2
		   AND NOT EXISTS (
			SELECT 1 FROM contact_phone dup
			 WHERE dup.contact_id = $2 AND dup.phone = was.phone AND dup.archived_at IS NULL)`,
		phoneID, contactID)
	if err != nil {
		return false, fmt.Errorf("contacts: bringing the replaced number back: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, touchChildSetParent(ctx, tx, entityContact, contactID.UUID)
}
