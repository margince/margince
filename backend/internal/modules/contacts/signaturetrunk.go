// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const correctNumberArg = "correct"

var bracketedSignatureNumber = regexp.MustCompile(strings.TrimPrefix(values.NationalTrunkMarkPattern, "^") + `[0-9() ./\t-]*[0-9]`)

func provenSignatureNumber(stored, snippet string) string {
	for _, raw := range bracketedSignatureNumber.FindAllString(snippet, -1) {
		old, err := values.ParsePhone(strings.Replace(raw, "(0)", "0", 1))
		if err != nil || old.String() != stored {
			continue
		}
		corrected, err := values.ParsePhone(raw)
		if err == nil && corrected.String() != stored && corrected.CountryCode() == old.CountryCode() {
			return corrected.String()
		}
	}
	return ""
}

// CorrectSignatureTrunksTx leaves user edits untouched when repairing imported numbers.
func CorrectSignatureTrunksTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, matcher ConsumerMailReader) (SignaturePhoneRepairPage, error) {
	var page SignaturePhoneRepairPage
	if err := auth.RequireSystem(ctx); err != nil {
		return page, err
	}
	actor, err := storekit.Actor(ctx)
	if err != nil {
		return page, err
	}
	rows, err := tx.Query(ctx, `SELECT c.id FROM contact c WHERE c.id>@after AND c.archived_at IS NULL
 AND EXISTS(SELECT 1 FROM contact_phone p WHERE p.contact_id=c.id AND `+signaturePhoneSubjects+` AND `+signaturePhoneUncorrected+`)
 ORDER BY c.id LIMIT @limit`, pgx.StrictNamedArgs{afterCursorArg: after, signaturePhoneLimitParam: limit, auditKeySource: enrichSource})
	if err != nil {
		return page, err
	}
	page.Scanned, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return page, err
	}
	for _, id := range page.Scanned {
		if err := auth.HoldWritableLive(ctx, tx, entityContact, id); err != nil {
			return page, err
		}
		contact := ids.From[ids.ContactKind](id)
		changed, err := correctSignatureNumbers(ctx, tx, contact)
		if err != nil {
			return page, err
		}
		if !changed {
			continue
		}
		if err := touchChildSetParent(ctx, tx, entityContact, id); err != nil {
			return page, err
		}
		if err := auditSignatureChange(ctx, tx, contact, []string{fieldPhone}, "correct a bracketed trunk zero in a signature"); err != nil {
			return page, err
		}
		if err := recheckContactForDuplicates(ctx, tx, contact, enrichSource, actor.ID, matcher); err != nil {
			return page, err
		}
		page.Changed++
	}
	return page, nil
}

type signatureNumberProof struct {
	ID       ids.UUID
	Phone    string
	Evidence string
}

func correctSignatureNumbers(ctx context.Context, tx pgx.Tx, contact ids.ContactID) (bool, error) {
	corrected, err := correctedProfileFieldNames(ctx, tx, contact, []string{fieldPhone})
	if err != nil || corrected[fieldPhone] {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT p.id,p.phone,coalesce(f.evidence_snippet,'')
 FROM contact_phone p JOIN contact_profile_field f ON f.contact_id=p.contact_id AND f.field='phone' AND f.value_key=p.phone
 WHERE p.contact_id=@contact AND f.source=@source AND `+signaturePhoneSubjects+`
 ORDER BY p.id FOR UPDATE OF p`, pgx.StrictNamedArgs{contactKey: contact, auditKeySource: enrichSource})
	if err != nil {
		return false, err
	}
	proofs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[signatureNumberProof])
	if err != nil {
		return false, err
	}
	changed := false
	for _, proof := range proofs {
		corrected := provenSignatureNumber(proof.Phone, proof.Evidence)
		if corrected == "" {
			continue
		}
		if !changed {
			if err := moveLegacyEvidence(ctx, tx, entityContact, contact.UUID); err != nil {
				return false, err
			}
		}
		if err := repairSignatureNumber(ctx, tx, contact, proof, corrected); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

func repairSignatureNumber(ctx context.Context, tx pgx.Tx, contact ids.ContactID, proof signatureNumberProof, corrected string) error {
	var twin *ids.UUID
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM contact_phone WHERE contact_id=@contact AND phone=@correct AND archived_at IS NULL ORDER BY is_primary DESC,id LIMIT 1 FOR UPDATE)`, pgx.StrictNamedArgs{contactKey: contact, correctNumberArg: corrected}).Scan(&twin); err != nil {
		return err
	}
	if twin == nil {
		if _, err := tx.Exec(ctx, `UPDATE contact_phone SET phone=@correct WHERE id=@id`, pgx.StrictNamedArgs{correctNumberArg: corrected, "id": proof.ID}); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE contact_phone SET archived_at=now() WHERE id=@id`, pgx.StrictNamedArgs{"id": proof.ID}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE contact_phone live SET is_primary=live.is_primary OR old.is_primary,position=old.position
 FROM contact_phone old WHERE live.id=@twin AND old.id=@id`, pgx.StrictNamedArgs{"twin": *twin, "id": proof.ID}); err != nil {
			return err
		}
	}
	return rekeySignaturePhone(ctx, tx, contact, proof.Phone, corrected)
}
