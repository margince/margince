// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

// ErrThreadVerdictPending asks the caller to compare again later. A verdict still to
// land decides whether a model may read the sent mail or a message behind a task.
var ErrThreadVerdictPending = errors.New("activities: a mail's thread verdict has not landed")

// TieEnqueue schedules a comparison in the transaction that found the tie.
type TieEnqueue func(context.Context, pgx.Tx, ids.ActivityID, string) error

// WithTieEnqueue leaves ambiguous tasks open without a comparison worker.
func (s *Store) WithTieEnqueue(enqueue TieEnqueue) *Store { s.enqueueTie = enqueue; return s }

// ComparisonRow freezes the text and file names used to judge a reply.
type ComparisonRow struct {
	ID            ids.UUID
	Version       int64
	Subject, Body string
	Files         []string
}

// The first row is the mail. A re-key or a thread merge raises its version but
// leaves its text and files alone, so those are stamped instead.
func tieStamp(rows []ComparisonRow) string {
	var stamp strings.Builder
	for i, row := range rows {
		if i == 0 {
			fmt.Fprintf(&stamp, "%s:%q:%q:%q;", row.ID, row.Subject, row.Body, row.Files)
			continue
		}
		fmt.Fprintf(&stamp, "%s:%d:%q;", row.ID, row.Version, row.Files)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(stamp.String())))
}

// readTieTx runs under the caller's lock on the tied tasks. It must not lock the
// mail: a settlement already holds the delivery, which comes after the mail.
func readTieTx(ctx context.Context, tx pgx.Tx, mail ids.ActivityID, tied []ids.UUID) ([]ComparisonRow, error) {
	rows, err := tx.Query(ctx, `SELECT a.id,a.version,coalesce(a.subject,''),coalesce(a.body,''),
 ARRAY(SELECT f.filename FROM attachment f WHERE f.entity_type='activity' AND f.entity_id=a.id AND NOT f.bytes_withheld AND f.archived_at IS NULL ORDER BY f.id)
 FROM activity a WHERE (a.id=@mail OR a.id=ANY(@tasks)) AND a.archived_at IS NULL AND a.restricted_at IS NULL
 ORDER BY a.id=@mail DESC,a.id`, pgx.StrictNamedArgs{IdentityKindMail: mail, "tasks": tied})
	if err != nil {
		return nil, err
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ComparisonRow])
	if err != nil || len(result) != 1+len(tied) {
		return nil, err
	}
	return result, nil
}

// CompareAnswers reads under lock on both sides of the model call. A changed
// candidate set invalidates every verdict, including one on an unchanged task.
func (s *Store) CompareAnswers(ctx context.Context, mail ids.ActivityID, stamp string, judge func([]ComparisonRow) (map[ids.UUID]bool, error)) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	var snapshot []ComparisonRow
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		snapshot, err = currentTieTx(ctx, tx, mail, stamp)
		return err
	}); err != nil || len(snapshot) == 0 {
		return err
	}
	done, err := judge(snapshot)
	if err != nil || len(done) == 0 {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := currentTieTx(ctx, tx, mail, stamp)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, task := range rows[1:] {
			if done[task.ID] {
				if _, err := s.completeAnswerTx(ctx, tx, mail, task.ID, UpdateActivityInput{}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// currentTieTx locks the mail before its delivery, as the re-key and the thread merge do.
func currentTieTx(ctx context.Context, tx pgx.Tx, mail ids.ActivityID, stamp string) ([]ComparisonRow, error) {
	if _, err := storekit.LockRow(ctx, tx, "activity", mail.UUID, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	bounced, chat, err := lockDeliveryTx(ctx, tx, mail)
	if err != nil || bounced || chat {
		return nil, err
	}
	private, err := privateMailRequests(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Not in the locking statement: a statement that waited still reads its older snapshot.
	var human string
	var judgeable, awaited bool
	err = tx.QueryRow(ctx, `SELECT `+answeringSenderSQL("sent")+`,`+comparableSQL("sent", private)+`,`+comparisonWaitsSQL("sent", private)+`
 FROM activity sent WHERE sent.id=@mail AND `+answeringMailSQL("sent"), pgx.StrictNamedArgs{IdentityKindMail: mail}).Scan(&human, &judgeable, &awaited)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil || human == "" {
		return nil, err
	}
	if awaited {
		return nil, ErrThreadVerdictPending
	}
	if !judgeable {
		return nil, nil
	}
	var tied []ids.UUID
	if _, err := mailAnswerTx(ctx, tx, mail, human, nil, &tied); err != nil || len(tied) < 2 {
		return nil, err
	}
	rows, err := readTieTx(ctx, tx, mail, tied)
	if err != nil || tieStamp(rows) != stamp {
		return nil, err
	}
	if readable, err := sourcesComparableTx(ctx, tx, tied, private); err != nil || !readable {
		return nil, err
	}
	return rows, nil
}

// sourcesComparableTx is whether a model may read every message whose words the
// tasks can carry. One refusal stops the whole comparison: without that task, the
// model would choose from an incomplete set.
func sourcesComparableTx(ctx context.Context, tx pgx.Tx, tasks []ids.UUID, private bool) (bool, error) {
	var readable, awaited bool
	if err := tx.QueryRow(ctx, `SELECT coalesce(bool_and(`+comparableSQL("source", private)+` AND NOT (evidence.live AND source.archived_at IS NOT NULL)),true),coalesce(bool_or(`+comparisonWaitsSQL("source", private)+`),false)
 FROM activity task CROSS JOIN LATERAL (`+auth.TaskEvidenceSQL("task")+`) evidence JOIN activity source ON source.id=evidence.id
 WHERE task.id=ANY(@tasks)`,
		pgx.StrictNamedArgs{"tasks": tasks}).Scan(&readable, &awaited); err != nil {
		return false, err
	}
	if awaited {
		return false, ErrThreadVerdictPending
	}
	return readable, nil
}

// comparableSQL is whether a model may read mail alias, sent or a task's source, to compare tasks.
func comparableSQL(alias string, private bool) string {
	return `(` + judgeableAudienceSQL(alias, private) + ` AND NOT ` + auth.ActivityRestrictedSQL(alias+".id") + `
   AND NOT (` + uncapturedSQL(alias) + ` AND ` + threadverdict.AnySeatHoldsSQL(alias) + `))`
}

// comparisonWaitsSQL is whether a verdict on mail alias's thread is awaited first.
func comparisonWaitsSQL(alias string, private bool) string {
	return `(NOT ` + auth.ActivityRestrictedSQL(alias+".id") + ` AND (` + awaitsVerdictSQL(alias) + `
   OR (` + judgeableAudienceSQL(alias, private) + ` AND ` + uncapturedSQL(alias) + ` AND ` + threadverdict.AnySeatAwaitsSQL(alias) + `)))`
}

// uncapturedSQL is true until a mailbox captures its copy of mail alias. Such mail
// has no importing seat to ask, so its thread is asked about every seat.
func uncapturedSQL(alias string) string {
	return `NOT EXISTS (SELECT 1 FROM capture_import copy WHERE copy.activity_id=` + alias + `.id)`
}
