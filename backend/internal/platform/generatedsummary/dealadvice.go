// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package generatedsummary

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DealAdvice is the sentence Home shows under one deal for its owner, and what
// it was written from. It is one row per deal and owner. An empty Text records
// a model call that gave no sentence, so the same evidence is not asked twice.
type DealAdvice struct {
	DealID, OwnerID ids.UUID
	Text            string
	// Fingerprint is DealAdviceFingerprintSQL of the deal when the sentence was
	// written. An empty one marks a call that failed, which a later pass retries.
	Fingerprint string
	// Evidence lists every activity the sentence cites.
	Evidence []ids.UUID
	// Seen lists every activity the model was shown, cited or not. The sentence
	// may be built on any of them, so a reader sees it only while able to open
	// all of them. Evidence is a subset of Seen.
	Seen []ids.UUID
	// InputKey is the status line fingerprint of the admitted input, the prompt,
	// the routing version and the language. RoutingKey is its prompt and routing
	// part, which the nightly pass compares without reading any activity.
	InputKey, RoutingKey string
	Language             string
	WrittenAt            time.Time
	ModelRunID           *ids.UUID
}

// dealAdviceTurn is the turn a save of the sentence shares with a purge.
const dealAdviceTurn = "deal_advice"

// DealAdviceFingerprintSQL is the evidence fingerprint of the deal named by
// alias, as one SQL expression. It covers the stored standing. It also covers
// the version of each activity the standing cites. The last part is the count
// and last change of the other activities filed on the deal. Tasks are left out. A new mail changes it at
// capture, before the standing is recomputed. So does an edit of a cited mail.
func DealAdviceFingerprintSQL(alias string) string {
	return `md5(concat_ws('|', coalesce(` + alias + `.standing::text, ''),
		(SELECT string_agg(cited.id::text || ':' || cited.version::text, ',' ORDER BY cited.id)
		   FROM activity cited
		  WHERE cited.id IN (SELECT jsonb_array_elements_text(` + alias + `.standing->'evidence')::uuid)),
		(SELECT count(*) || ':' || coalesce(max(filed.updated_at)::text, '')
		   FROM activity_link filed_on JOIN activity filed ON filed.id = filed_on.activity_id
		  WHERE filed_on.deal_id = ` + alias + `.id AND filed.kind <> 'task' AND filed.archived_at IS NULL)))`
}

// DealAdviceTarget is a deal a sentence can be written for.
type DealAdviceTarget struct {
	DealID, OwnerID ids.UUID
	// OwnerLocale is the display language the owner chose, empty when none.
	OwnerLocale string
	// Fingerprint is the deal's current evidence fingerprint.
	Fingerprint string
	// Evidence lists the activities the stored standing cites, in id order.
	Evidence []ids.UUID
	// Shown is the sentence row of this owner, if there is one.
	Shown *DealAdvice
}

// ReadDealAdviceTargetTx reads what one rewrite needs about the deal: its
// owner, the evidence its standing cites, the fingerprint now and the row it
// replaces. It answers false for a deal that is not open, has no owner or has
// no stored standing that cites anything.
func ReadDealAdviceTargetTx(ctx context.Context, tx pgx.Tx, deal ids.UUID) (DealAdviceTarget, bool, error) {
	target := DealAdviceTarget{DealID: deal}
	var (
		shown                       DealAdvice
		shownFingerprint, shownText *string
		shownEvidence, shownSeen    []ids.UUID
		shownInput, shownRouting    *string
		shownLanguage               *string
		shownAt                     *time.Time
		shownRun                    *ids.UUID
	)
	err := tx.QueryRow(ctx, `
		SELECT d.owner_id, COALESCE(u.locale, ''), `+DealAdviceFingerprintSQL("d")+`,
		       ARRAY(SELECT jsonb_array_elements_text(d.standing->'evidence')::uuid ORDER BY 1),
		       h.fingerprint, h.text, h.evidence, h.seen, h.input_key, h.routing_key, h.language, h.written_at, h.model_run_id
		  FROM deal d
		  JOIN app_user u ON u.id = d.owner_id
		  LEFT JOIN deal_advice h ON h.deal_id = d.id AND h.owner_id = d.owner_id
		 WHERE d.id = $1 AND d.status = 'open' AND d.archived_at IS NULL AND d.owner_id IS NOT NULL
		   AND d.standing IS NOT NULL`, deal).Scan(
		&target.OwnerID, &target.OwnerLocale, &target.Fingerprint, &target.Evidence,
		&shownFingerprint, &shownText, &shownEvidence, &shownSeen, &shownInput, &shownRouting,
		&shownLanguage, &shownAt, &shownRun)
	if errors.Is(err, pgx.ErrNoRows) {
		return DealAdviceTarget{}, false, nil
	}
	if err != nil {
		return DealAdviceTarget{}, false, fmt.Errorf("read the deal a Home sentence is written for: %w", err)
	}
	if shownFingerprint != nil && shownText != nil && shownLanguage != nil && shownAt != nil &&
		shownInput != nil && shownRouting != nil {
		shown = DealAdvice{
			DealID: deal, OwnerID: target.OwnerID, Text: *shownText, Fingerprint: *shownFingerprint,
			Evidence: shownEvidence, Seen: shownSeen, InputKey: *shownInput, RoutingKey: *shownRouting,
			Language: *shownLanguage, WrittenAt: *shownAt, ModelRunID: shownRun,
		}
		target.Shown = &shown
	}
	return target, len(target.Evidence) > 0, nil
}

// SaveDealAdvice replaces the owner's row for the deal, on the terms Save
// stores a summary. It stores only while the standing still gives the
// fingerprint the sentence came from. The deal must still belong to the owner,
// whom the store locks as it checks. A stale rewrite for a former owner stores
// nothing and deletes nothing. Rows of other owners are removed.
func SaveDealAdvice(ctx context.Context, pool *pgxpool.Pool, advice DealAdvice, standing Standing) error {
	return inTurn(ctx, pool, dealAdviceTurn, DealAdviceStanding(advice.Fingerprint, advice.OwnerID), standing,
		func(tx pgx.Tx) error { return saveDealAdviceTx(ctx, tx, advice) })
}

// DealAdviceStanding is what a Standing function answers for a sentence: the
// evidence fingerprint and the owner the sentence is for.
func DealAdviceStanding(fingerprint string, owner ids.UUID) string {
	return fingerprint + "\x00" + owner.String()
}

// RecordDealAdviceAttempt stamps the owner's row with the time of a model call
// that gave no sentence, so the call floor counts it. It keeps no text. An empty
// fingerprint marks a failed call, which the nightly pass tries again.
func RecordDealAdviceAttempt(ctx context.Context, pool *pgxpool.Pool, advice DealAdvice, standing Standing) error {
	advice.Text, advice.Evidence, advice.Seen = "", []ids.UUID{}, []ids.UUID{}
	return SaveDealAdvice(ctx, pool, advice, standing)
}

func saveDealAdviceTx(ctx context.Context, tx pgx.Tx, advice DealAdvice) error {
	if advice.Evidence == nil {
		advice.Evidence = []ids.UUID{}
	}
	if advice.Seen == nil {
		advice.Seen = []ids.UUID{}
	}
	// The owner as of this transaction, locked until it ends, so a handover
	// cannot slip in between this check and the write.
	var current *ids.UUID
	if err := tx.QueryRow(ctx,
		`SELECT owner_id FROM deal WHERE id = $1 AND archived_at IS NULL FOR SHARE`, advice.DealID).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lock the owner of a deal before storing its Home sentence: %w", err)
	}
	if current == nil || *current != advice.OwnerID {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO deal_advice (deal_id, owner_id, text, fingerprint, evidence, seen, input_key, routing_key,
		                         language, written_at, model_run_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (deal_id, owner_id) DO UPDATE
		SET text = EXCLUDED.text, fingerprint = EXCLUDED.fingerprint, evidence = EXCLUDED.evidence,
		    seen = EXCLUDED.seen, input_key = EXCLUDED.input_key, routing_key = EXCLUDED.routing_key,
		    language = EXCLUDED.language, written_at = EXCLUDED.written_at, model_run_id = EXCLUDED.model_run_id`,
		advice.DealID, advice.OwnerID, advice.Text, advice.Fingerprint, advice.Evidence, advice.Seen,
		advice.InputKey, advice.RoutingKey, advice.Language, advice.WrittenAt, advice.ModelRunID); err != nil {
		return fmt.Errorf("store the Home sentence of a deal: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM deal_advice WHERE deal_id = $1 AND owner_id <> $2`, advice.DealID, advice.OwnerID); err != nil {
		return fmt.Errorf("delete the Home sentences of a deal's former owners: %w", err)
	}
	return nil
}

// LastModelCallTx is when a model last wrote for the deal. The Home sentence
// counts, a stamped failure too, and so does the deal card. Both read it, so
// one deal costs one call in the floor.
func LastModelCallTx(ctx context.Context, tx pgx.Tx, deal ids.UUID) (time.Time, bool, error) {
	var last *time.Time
	if err := tx.QueryRow(ctx, `
		SELECT max(called) FROM (
			SELECT written_at AS called FROM deal_advice WHERE deal_id = $1
			UNION ALL
			SELECT generated_at FROM generated_summary WHERE deal_id = $1 AND generated_by = 'model') calls`,
		deal).Scan(&last); err != nil {
		return time.Time{}, false, fmt.Errorf("read when a model last wrote for a deal: %w", err)
	}
	if last == nil {
		return time.Time{}, false, nil
	}
	return *last, true, nil
}

// StaleDealAdviceTx lists open deals after the given id whose owner has no
// current sentence row. That means none was written, or other evidence was
// used, or the call failed. It also means another prompt or routing
// (routingKey) or another language than the owner reads now (the owner's
// locale, else baseLanguage). A deal whose standing cites nothing is left out.
// A night with no changes finds none.
func StaleDealAdviceTx(
	ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, routingKey, baseLanguage string,
) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT d.id FROM deal d
		  JOIN app_user u ON u.id = d.owner_id
		  LEFT JOIN deal_advice h ON h.deal_id = d.id AND h.owner_id = d.owner_id
		 WHERE d.id > $1 AND d.status = 'open' AND d.archived_at IS NULL AND d.owner_id IS NOT NULL
		   AND d.standing IS NOT NULL AND jsonb_array_length(d.standing->'evidence') > 0
		   AND (h.deal_id IS NULL OR h.fingerprint <> `+DealAdviceFingerprintSQL("d")+`
		        OR h.routing_key <> $3 OR h.language <> coalesce(u.locale, $4))
		 ORDER BY d.id LIMIT $2`, after, limit, routingKey, baseLanguage)
	if err != nil {
		return nil, fmt.Errorf("list the deals whose Home sentence is out of date: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// forgetDealAdviceTx deletes the sentences of these deals. It also deletes every sentence
// that cites an activity filed on one of the contacts or one already gone,
// since it may quote them.
func forgetDealAdviceTx(ctx context.Context, tx pgx.Tx, deals, contacts []ids.UUID) error {
	if _, err := tx.Exec(ctx, shareTurn, dealAdviceTurn); err != nil {
		return fmt.Errorf("take the turn to purge Home sentences: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM deal_advice
		 WHERE deal_id = ANY($1)
		    OR seen && ARRAY(SELECT activity_id FROM activity_link WHERE contact_id = ANY($2))
		    OR EXISTS (SELECT 1 FROM unnest(seen) cited
		                WHERE NOT EXISTS (SELECT 1 FROM activity WHERE activity.id = cited))`,
		deals, contacts); err != nil {
		return fmt.Errorf("delete the Home sentences that may quote a contact: %w", err)
	}
	return nil
}
