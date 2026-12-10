// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package generatedsummary

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Kind names which summary of a record a row holds.
type Kind string

// The kinds mirror the CHECK on generated_summary.kind.
const (
	KindCompanyBrief     Kind = "company_brief"
	KindCompanyDossier   Kind = "company_dossier"
	KindCompanyGrowthFit Kind = "company_growth_fit"
	KindContactBrief     Kind = "contact_brief"
	KindDealStatusCard   Kind = "deal_status_card"
)

// Subject is one kind of summary about one record.
type Subject struct {
	kind   Kind
	record ids.UUID
}

// CompanyBrief is the account brief of a company.
func CompanyBrief(id ids.CompanyID) Subject {
	return Subject{kind: KindCompanyBrief, record: id.UUID}
}

// CompanyDossier is the dossier of a company.
func CompanyDossier(id ids.CompanyID) Subject {
	return Subject{kind: KindCompanyDossier, record: id.UUID}
}

// CompanyGrowthFit is the growth reading of a company.
func CompanyGrowthFit(id ids.CompanyID) Subject {
	return Subject{kind: KindCompanyGrowthFit, record: id.UUID}
}

// ContactBrief is the relationship brief of a contact.
func ContactBrief(id ids.ContactID) Subject {
	return Subject{kind: KindContactBrief, record: id.UUID}
}

// DealStatusCard is the status card of a deal.
func DealStatusCard(id ids.DealID) Subject {
	return Subject{kind: KindDealStatusCard, record: id.UUID}
}

// Entry is one stored summary and what its reader needs to judge it stale.
type Entry struct {
	Fingerprint string
	GeneratedAt time.Time
	GeneratedBy string
	Payload     []byte
}

// keySlot is the key column a kind is held in: company, contact or deal. The
// table's own CHECK demands that the other two stay empty.
func keySlot(kind Kind) (int, error) {
	switch kind {
	case KindCompanyBrief, KindCompanyDossier, KindCompanyGrowthFit:
		return 0, nil
	case KindContactBrief:
		return 1, nil
	case KindDealStatusCard:
		return 2, nil
	}
	return 0, fmt.Errorf("generated summary: %q is not a kind of summary", kind)
}

// ReadEachTx answers this reader's summaries of one kind, by the record each
// is about. A record with no stored summary is absent from the answer.
//
// The reader is part of the key because a summary is written from what that
// reader may see.
func ReadEachTx(
	ctx context.Context, tx pgx.Tx, reader ids.UserID, kind Kind, records []ids.UUID,
) (map[ids.UUID]Entry, error) {
	slot, err := keySlot(kind)
	if err != nil {
		return nil, err
	}
	var keys [3][]ids.UUID
	keys[slot] = records
	rows, err := tx.Query(ctx, `
		SELECT coalesce(company_id, contact_id, deal_id),
		       fingerprint, generated_at, generated_by, payload
		  FROM generated_summary
		 WHERE user_id = $1 AND kind = $2
		   AND (company_id = ANY($3) OR contact_id = ANY($4) OR deal_id = ANY($5))`,
		reader, kind, keys[0], keys[1], keys[2])
	if err != nil {
		return nil, fmt.Errorf("read the generated summaries: %w", err)
	}
	defer rows.Close()
	found := make(map[ids.UUID]Entry, len(records))
	for rows.Next() {
		var record ids.UUID
		var entry Entry
		if err := rows.Scan(&record, &entry.Fingerprint, &entry.GeneratedAt,
			&entry.GeneratedBy, &entry.Payload); err != nil {
			return nil, fmt.Errorf("read the generated summaries: %w", err)
		}
		found[record] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the generated summaries: %w", err)
	}
	return found, nil
}

// SaveTx replaces the summary stored for this reader.
func SaveTx(ctx context.Context, tx pgx.Tx, reader ids.UserID, subject Subject, written Entry) error {
	slot, err := keySlot(subject.kind)
	if err != nil {
		return err
	}
	var keys [3]*ids.UUID
	keys[slot] = &subject.record
	arguments := []any{
		reader, subject.kind, keys[0], keys[1], keys[2],
		written.Fingerprint, written.GeneratedAt, written.GeneratedBy, written.Payload,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO generated_summary (user_id, kind, company_id, contact_id, deal_id,
		                               fingerprint, generated_at, generated_by, payload)
		VALUES (`+database.Placeholders(arguments)+`)
		ON CONFLICT (user_id, kind, company_id, contact_id, deal_id) DO UPDATE
		SET fingerprint = EXCLUDED.fingerprint,
		    generated_at = EXCLUDED.generated_at,
		    generated_by = EXCLUDED.generated_by,
		    payload = EXCLUDED.payload`, arguments...); err != nil {
		return fmt.Errorf("store the generated summary: %w", err)
	}
	return nil
}

// keyColumns names the key column of each slot keySlot answers.
var keyColumns = [3]string{"company_id", "contact_id", "deal_id"}

// Read is the summary written from the input fingerprint digests: the reader's
// own row, else another reader's from that input, else the reader's stale one. An empty fingerprint reads the reader's own row alone.
//
// The input comes from the reader's own gated read, so an equal fingerprint
// means equal facts. A kind whose text rests on more names the reader in its
// fingerprint, as the deal status card does.
func Read(
	ctx context.Context, pool *pgxpool.Pool, reader ids.UserID, subject Subject, fingerprint string,
) (Entry, bool, error) {
	slot, err := keySlot(subject.kind)
	if err != nil {
		return Entry{}, false, err
	}
	var arguments []any
	arg := func(value any) string {
		arguments = append(arguments, value)
		return "$" + strconv.Itoa(len(arguments))
	}
	kind, record, own, current := arg(subject.kind), arg(subject.record), arg(reader), arg(fingerprint)
	query := `
		SELECT fingerprint, generated_at, generated_by, payload
		  FROM generated_summary
		 WHERE kind = ` + kind + ` AND ` + keyColumns[slot] + ` = ` + record + `
		   AND (user_id = ` + own + ` OR (fingerprint = ` + current + ` AND ` + current + ` <> ''))
		 ORDER BY fingerprint = ` + current + ` DESC, user_id = ` + own + ` DESC,
		          generated_by = 'model' DESC, generated_at DESC
		 LIMIT 1`
	var entry Entry
	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, query, arguments...).Scan(
			&entry.Fingerprint, &entry.GeneratedAt, &entry.GeneratedBy, &entry.Payload)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("read the generated summary: %w", err)
	}
	return entry, true, nil
}

// A save takes a turn alone and a purge shares it, each until it commits. A
// save and a purge of one turn then never run through each other, and two
// purges never wait on each other.
//
// A summary's turn is its record. A task explanation and a status line are
// purged by what they may quote, which names no record, so each table is one turn.
const (
	takeTurnAlone = `SELECT pg_advisory_xact_lock(hashtextextended('generated_summary:' || $1::text, 0))`
	shareTurn     = `SELECT pg_advisory_xact_lock_shared(hashtextextended('generated_summary:' || $1::text, 0))`
	shareTurns    = `
		SELECT pg_advisory_xact_lock_shared(hashtextextended('generated_summary:' || record::text, 0))
		  FROM unnest($1::uuid[] || $2::uuid[]) AS record`

	taskExplanationTurn = "task_explanation"
	standingLineTurn    = "standing_line"
)

// Standing reads the fingerprint a record gives now. It runs inside the save's
// transaction, and every store it reaches joins that transaction.
type Standing func(context.Context) (string, error)

// Save stores a summary only while its record still gives the fingerprint it
// was written from. One composed before an erasure then cannot land after it.
//
// Generation reads the record, waits on a model and then saves, and an erasure
// can run whole inside that wait. Taking the turn waits out a purge in flight,
// so standing reads the record as that erasure left it. A purge that starts
// later waits for this save and deletes what it stored.
func Save(
	ctx context.Context, pool *pgxpool.Pool, reader ids.UserID, subject Subject, written Entry, standing Standing,
) error {
	return inTurn(ctx, pool, subject.record.String(), written.Fingerprint, standing, func(tx pgx.Tx) error {
		return SaveTx(ctx, tx, reader, subject, written)
	})
}

// inTurn runs store with the turn held alone, and only while standing still
// gives the fingerprint the prose was written from.
func inTurn(
	ctx context.Context, pool *pgxpool.Pool, turn, fingerprint string, standing Standing, store func(pgx.Tx) error,
) error {
	// Detached, because a snapshot opened before the model call cannot see the erasure.
	return database.WithWriteTx(database.Detached(ctx), pool, func(ctx context.Context) error {
		if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			// Set here, because under a stricter default the wait below would
			// fix the snapshot before the purge it waits for commits.
			if _, err := tx.Exec(ctx, `SET TRANSACTION ISOLATION LEVEL READ COMMITTED`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, takeTurnAlone, turn)
			return err
		}); err != nil {
			return fmt.Errorf("wait for a purge of generated prose: %w", err)
		}
		current, err := standing(ctx)
		if err != nil {
			return err
		}
		if current != fingerprint {
			return nil
		}
		return database.WithTx(ctx, pool, store)
	})
}
