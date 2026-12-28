// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// sharedContactPhones are the live numbers both contacts hold, in order.
func sharedContactPhones(ctx context.Context, tx pgx.Tx, left, right ids.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT l.phone FROM contact_phone l
		JOIN contact_phone r ON r.phone = l.phone
		WHERE l.contact_id = @left AND r.contact_id = @right
		  AND l.archived_at IS NULL AND r.archived_at IS NULL
		ORDER BY l.phone`, pgx.StrictNamedArgs{"left": left, "right": right})
	if err != nil {
		return nil, fmt.Errorf("contacts: reading the shared phone numbers: %w", err)
	}
	shared, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("contacts: reading the shared phone numbers: %w", err)
	}
	return shared, nil
}

// sharedContactPhone answers the first number both contacts hold that is not a
// company line. found is false when they share none, or only company lines.
func sharedContactPhone(ctx context.Context, tx pgx.Tx, consumerMail *freemail.Matcher, left, right ids.UUID) (string, bool, error) {
	shared, _, found, err := sharedPhoneVerdict(ctx, tx, consumerMail, left, right)
	return shared, found, err
}

// sharedPhoneVerdict is sharedContactPhone that also says whether the pair
// shared any number at all, so a caller can tell a company line from no match.
func sharedPhoneVerdict(ctx context.Context, tx pgx.Tx, consumerMail *freemail.Matcher, left, right ids.UUID) (string, bool, bool, error) {
	numbers, err := sharedContactPhones(ctx, tx, left, right)
	if err != nil {
		return "", false, false, err
	}
	number, found, err := firstKeptNumber(numbers, func(number string) ([]phoneHolder, error) {
		return phoneHolders(ctx, tx, number)
	}, left, right, consumerMail)
	return number, len(numbers) > 0, found, err
}

// firstKeptNumber answers the first number that is not a company line for the pair.
func firstKeptNumber(numbers []string, holdersOf func(string) ([]phoneHolder, error), left, right ids.UUID, consumerMail *freemail.Matcher) (string, bool, error) {
	for _, number := range numbers {
		holders, err := holdersOf(number)
		if err != nil {
			return "", false, err
		}
		if phoneNamesAgree(holderName(holders, left), holderName(holders, right)) && !isCompanyLine(holders, left, right, consumerMail) {
			return number, true, nil
		}
	}
	return "", false, nil
}

func refreshContactPhoneEvidence(ctx context.Context, tx pgx.Tx, pair openPair, left, right contactSide, score float64) error {
	evidence := nearMatchEvidence(fieldFullName, left.name, right.name, score)
	if score < dedupeReviewThreshold {
		if namesCollideAsPair(left.name, left.emails, right.name, right.emails) {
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

// phoneHolder is one live address of a contact that holds a number.
type phoneHolder struct {
	id    ids.UUID
	email string
	name  string
}

// phoneHolders reads the live addresses of every contact holding phone. A
// holder with no address still comes back, with an empty one.
func phoneHolders(ctx context.Context, tx pgx.Tx, phone string) ([]phoneHolder, error) {
	rows, err := tx.Query(ctx, `SELECT p.contact_id, coalesce(e.email, ''), c.full_name FROM contact_phone p
 JOIN contact c ON c.id=p.contact_id AND c.archived_at IS NULL
		LEFT JOIN contact_email e ON e.contact_id = p.contact_id AND e.archived_at IS NULL
		WHERE p.phone = @number AND p.archived_at IS NULL`, pgx.StrictNamedArgs{"number": phone})
	if err != nil {
		return nil, fmt.Errorf("contacts: reading who holds the shared number: %w", err)
	}
	holders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (phoneHolder, error) {
		var h phoneHolder
		return h, row.Scan(&h.id, &h.email, &h.name)
	})
	if err != nil {
		return nil, fmt.Errorf("contacts: reading who holds the shared number: %w", err)
	}
	return holders, nil
}

// isCompanyLine reports whether a number is a company's main line for the pair.
// Three or more contacts hold it on one company mail domain, both of the pair among them.
// Consumer mail domains group strangers, so they never make a company. A nil
// matcher is the shipped consumer-mail list.
func isCompanyLine(holders []phoneHolder, left, right ids.UUID, consumerMail *freemail.Matcher) bool {
	if consumerMail == nil {
		consumerMail = consumerMailBaseline
	}
	byDomain := map[string]map[ids.UUID]bool{}
	for _, h := range holders {
		domain := emailDomain(h.email)
		if domain == "" || consumerMail.IsConsumer(domain) {
			continue
		}
		if byDomain[domain] == nil {
			byDomain[domain] = map[ids.UUID]bool{}
		}
		byDomain[domain][h.id] = true
	}
	for _, held := range byDomain {
		if len(held) >= companyLinePhoneHolders && held[left] && held[right] {
			return true
		}
	}
	return false
}

// sharedPhoneEvidence is the evidence of two contacts that hold one number.
func sharedPhoneEvidence(number string) []map[string]any {
	return []map[string]any{{
		evidenceFieldKey:  fieldPhone,
		evidenceLeftKey:   number,
		evidenceRightKey:  number,
		evidenceSignalKey: evidenceSignalCollide,
		evidenceScoreKey:  identityConflictConfidence,
	}}
}

// keepSharedPhoneEvidence points a kept pair's evidence and score at the number
// that keeps it. Without it a pair would show a number that no longer supports
// it, or the name that first filed it. Nothing changes when it is the same.
func keepSharedPhoneEvidence(ctx context.Context, tx pgx.Tx, pair openPair, number string) error {
	encoded, err := json.Marshal(sharedPhoneEvidence(number))
	if err != nil {
		return fmt.Errorf("contacts: encoding the shared number's evidence: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE dedupe_candidate SET evidence = @evidence::jsonb, confidence = @score, version = version + 1
		WHERE id = @id AND (evidence IS DISTINCT FROM @evidence::jsonb OR confidence <> @score)`,
		pgx.StrictNamedArgs{"evidence": encoded, evidenceScoreKey: identityConflictConfidence, "id": pair.id})
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = storekit.Audit(ctx, tx, "update", auditEntityDedupe, pair.id,
		map[string]any{auditKeyConfidence: pair.confidence},
		map[string]any{auditKeyConfidence: identityConflictConfidence, auditKeyReason: "shared_phone_changed", "evidence": sharedPhoneEvidence(number)})
	return err
}

// lineHolderIDs are the distinct contacts among the holders other than the one
// excluded, in order of first appearance.
func lineHolderIDs(holders []phoneHolder, exclude ids.UUID) []ids.UUID {
	var out []ids.UUID
	for _, h := range holders {
		if h.id != exclude && !slices.Contains(out, h.id) {
			out = append(out, h.id)
		}
	}
	return out
}

// nameOf is a contact's id beside its name.
type nameOf struct {
	id   ids.UUID
	name string
}

// nameFor is the name held for the contact, or empty.
func nameFor(names []nameOf, id ids.UUID) string {
	for _, n := range names {
		if n.id == id {
			return n.name
		}
	}
	return ""
}

// idStrings spells ids for a uuid array parameter.
func idStrings(list []ids.UUID) []string {
	out := make([]string, 0, len(list))
	for _, id := range list {
		out = append(out, id.String())
	}
	return out
}

func holderName(holders []phoneHolder, id ids.UUID) string {
	for _, holder := range holders {
		if holder.id == id {
			return holder.name
		}
	}
	return ""
}
