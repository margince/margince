// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func sharedContactPhone(ctx context.Context, tx pgx.Tx, left, right ids.UUID) (string, bool, error) {
	var shared string
	err := tx.QueryRow(ctx, `SELECT l.phone FROM contact_phone l
		JOIN contact_phone r ON r.phone = l.phone
		WHERE l.contact_id = @left AND r.contact_id = @right
		  AND l.archived_at IS NULL AND r.archived_at IS NULL
		ORDER BY l.phone LIMIT 1`, pgx.StrictNamedArgs{"left": left, "right": right}).Scan(&shared)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("contacts: reading the shared phone number: %w", err)
	}
	return shared, true, nil
}

func refreshContactPhoneEvidence(ctx context.Context, tx pgx.Tx, pair openPair, left, right contactSide, score float64) error {
	evidence := nearMatchEvidence(fieldFullName, left.name, right.name, score)
	if score < dedupeReviewThreshold {
		if contactNamesCollide(left.name, right.name) {
			evidence = nameCollisionEvidence(left.name, right.name, score)
		} else if candidate, incumbent, variant := addressVariantPair(left.emails, right.emails); variant {
			evidence = addressVariantEvidence(candidate, incumbent)
			score = 0
		} else if linkedInProfilesMatch(left.linkedIn, right.linkedIn) {
			evidence = linkedInEvidence(left.linkedIn, right.linkedIn)
			score = 0
		}
	}
	encoded, err := json.Marshal(evidence)
	if err != nil {
		return fmt.Errorf("contacts: encoding the duplicate pair's current evidence: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE dedupe_candidate
		SET confidence = @score, evidence = @evidence, version = version + 1
		WHERE id = @id`, pgx.StrictNamedArgs{evidenceScoreKey: score, "evidence": encoded, "id": pair.id}); err != nil {
		return fmt.Errorf("contacts: updating the duplicate pair's current evidence: %w", err)
	}
	_, err = storekit.Audit(ctx, tx, "update", auditEntityDedupe, pair.id,
		map[string]any{auditKeyConfidence: pair.confidence},
		map[string]any{auditKeyConfidence: score, auditKeyReason: "shared_phone_removed", "evidence": evidence})
	return err
}

// collideEvidenceSQL answers whether every evidence line of the pair d is a
// collision on one of the given fields. Lane conflicts and unfamiliar evidence
// answer false, so they stand for a human to decide.
func collideEvidenceSQL(fields ...string) string {
	return `CASE WHEN jsonb_typeof(d.evidence) = 'array' THEN
	jsonb_array_length(d.evidence) > 0 AND NOT EXISTS (
		SELECT 1 FROM jsonb_array_elements(d.evidence) e
		WHERE e->>'field' IS NULL OR e->>'field' NOT IN ('` + strings.Join(fields, "', '") + `')
		   OR e->>'signal' IS DISTINCT FROM '` + evidenceSignalCollide + `')
	ELSE false END`
}

// isCompanyLine reports whether phone is a company's main line for the pair:
// three or more live contacts hold it on one mail domain, and both of the pair
// are among them. That is a switchboard, not a sign the colleagues are one contact.
func isCompanyLine(ctx context.Context, tx pgx.Tx, phone string, left, right ids.UUID) (bool, error) {
	var line bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM contact_phone p
		JOIN contact c ON c.id = p.contact_id AND c.archived_at IS NULL
		JOIN contact_email e ON e.contact_id = p.contact_id AND e.archived_at IS NULL
		WHERE p.phone = @phone AND p.archived_at IS NULL
		GROUP BY lower(split_part(e.email, '@', 2))
		HAVING count(DISTINCT p.contact_id) >= @holders
		   AND bool_or(p.contact_id = @left) AND bool_or(p.contact_id = @right))`,
		pgx.StrictNamedArgs{"phone": phone, "holders": companyLinePhoneHolders, "left": left, "right": right}).Scan(&line)
	if err != nil {
		return false, fmt.Errorf("contacts: checking whether the shared number is a company line: %w", err)
	}
	return line, nil
}
