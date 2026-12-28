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
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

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

func tieStamp(rows []ComparisonRow) string {
	var stamp strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&stamp, "%s:%d:%q;", row.ID, row.Version, row.Files)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(stamp.String())))
}

func readTieTx(ctx context.Context, tx pgx.Tx, mail ids.ActivityID, tied []ids.UUID) ([]ComparisonRow, error) {
	rows, err := tx.Query(ctx, `SELECT a.id,a.version,coalesce(a.subject,''),coalesce(a.body,''),
 ARRAY(SELECT f.filename FROM attachment f WHERE f.entity_type='activity' AND f.entity_id=a.id AND NOT f.bytes_withheld AND f.archived_at IS NULL ORDER BY f.id)
 FROM activity a WHERE (a.id=@mail OR a.id=ANY(@tasks)) AND a.archived_at IS NULL AND a.restricted_at IS NULL
 ORDER BY a.id=@mail DESC,a.id FOR UPDATE OF a`, pgx.StrictNamedArgs{IdentityKindMail: mail, "tasks": tied})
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

func currentTieTx(ctx context.Context, tx pgx.Tx, mail ids.ActivityID, stamp string) ([]ComparisonRow, error) {
	bounced, chat, err := lockDeliveryTx(ctx, tx, mail)
	if err != nil || bounced || chat {
		return nil, err
	}
	var human string
	err = tx.QueryRow(ctx, `SELECT `+answeringSenderSQL("sent")+` FROM activity sent WHERE sent.id=@mail AND `+answeringMailSQL("sent")+` FOR UPDATE OF sent`, pgx.StrictNamedArgs{IdentityKindMail: mail}).Scan(&human)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil || human == "" {
		return nil, err
	}
	var tied []ids.UUID
	if _, err := mailAnswerTx(ctx, tx, mail, human, nil, &tied); err != nil || len(tied) < 2 {
		return nil, err
	}
	rows, err := readTieTx(ctx, tx, mail, tied)
	if err != nil || tieStamp(rows) != stamp {
		return nil, err
	}
	return rows, nil
}
